package ginput

import (
	"bytes"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

const testTimeout = 3 * time.Second

// testTerm is a pseudo-terminal: tests type on the keyboard side and the
// library reads from tty.
type testTerm struct {
	t        *testing.T
	keyboard *os.File
	tty      *os.File
	scr      atomic.Pointer[screen] // output of the last read
}

func newTestTerm(t *testing.T) *testTerm {
	t.Helper()
	keyboard, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		if os.Getenv("CI") != "" { // skipping would hide that nothing was tested
			t.Fatalf("no pseudo-terminal available: %v", err)
		}
		t.Skipf("no pseudo-terminal available: %v", err)
	}
	t.Cleanup(func() { keyboard.Close() })
	var unlock, num int32
	for _, c := range []struct {
		req uintptr
		arg *int32
	}{{syscall.TIOCSPTLCK, &unlock}, {syscall.TIOCGPTN, &num}} {
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, keyboard.Fd(), c.req, uintptr(unsafe.Pointer(c.arg))); errno != 0 {
			t.Fatalf("pty ioctl: %v", errno)
		}
	}
	tty, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", num), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	return &testTerm{t: t, keyboard: keyboard, tty: tty}
}

func (tt *testTerm) setRows(rows int) { tt.setSize(rows, 80) }

func (tt *testTerm) setSize(rows, cols int) {
	tt.t.Helper()
	size := [4]uint16{uint16(rows), uint16(cols)}
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, tt.keyboard.Fd(), syscall.TIOCSWINSZ, uintptr(unsafe.Pointer(&size))); errno != 0 {
		tt.t.Fatalf("set terminal size: %v", errno)
	}
}

func (tt *testTerm) send(s string) {
	tt.t.Helper()
	if _, err := tt.keyboard.WriteString(s); err != nil {
		tt.t.Fatal(err)
	}
}

// screen is an output that signals the first write, which happens once the
// terminal is in raw mode.
type screen struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	once  sync.Once
	drawn chan struct{}
}

func newScreen() *screen { return &screen{drawn: make(chan struct{})} }

func (s *screen) Write(p []byte) (int, error) {
	s.once.Do(func() { close(s.drawn) })
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

// output returns everything drawn by the last read.
func (tt *testTerm) output() string {
	scr := tt.scr.Load()
	scr.mu.Lock()
	defer scr.mu.Unlock()
	return scr.buf.String()
}

type result struct {
	val      any
	err      error
	panicked any
}

// run calls read, sends each of keys once the first screen is drawn, and
// returns the outcome of read. It fails the test if read does not return.
func (tt *testTerm) run(scr *screen, read func() (any, error), keys ...string) (any, error) {
	tt.t.Helper()
	tt.scr.Store(scr)
	done := make(chan result, 1)
	go func() {
		var r result
		defer func() {
			r.panicked = recover()
			done <- r
		}()
		r.val, r.err = read()
	}()
	select {
	case <-scr.drawn:
	case r := <-done:
		tt.t.Fatalf("Read returned before drawing: %+v", r)
	case <-time.After(testTimeout):
		tt.t.Fatal("nothing drawn")
	}
	for i, k := range keys {
		if i > 0 {
			time.Sleep(20 * time.Millisecond) // separate keystrokes
		}
		tt.send(k)
	}
	select {
	case r := <-done:
		if r.panicked != nil {
			tt.t.Fatalf("Read panicked: %v", r.panicked)
		}
		return r.val, r.err
	case <-time.After(testTimeout):
		tt.t.Fatalf("Read did not return after keys %q", keys)
		return nil, nil
	}
}
