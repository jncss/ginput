// Package ginput – keyReader: splits raw terminal input into single keys.
package ginput

import (
	"os"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/term"
)

const (
	byteCtrlC = 3
	byteCtrlD = 4
	byteEsc   = 27
)

// resizePoll is how often the terminal size is checked while waiting for a key.
// Polling works on every platform, unlike the SIGWINCH signal.
const resizePoll = 200 * time.Millisecond

// escDelay is how long the rest of a key can take to arrive after its ESC byte, if
// a slow connection splits it. Otherwise, an arrow would be taken as Escape.
const escDelay = 50 * time.Millisecond

// waitEvent tells why keyReader.wait returned.
type waitEvent int

const (
	eventKey     waitEvent = iota // a key or a read error
	eventTimeout                  // the timeout fired
	eventResize                   // the terminal has a new size
)

// typeAhead holds input that was already read from a terminal when a Read
// call returned (e.g. the rest of a multi-line paste), so that the next Read
// on the same file receives it instead of losing it.
var typeAhead = struct {
	sync.Mutex
	m map[*os.File][]byte
}{m: make(map[*os.File][]byte)}

// keyMsg carries one key, or the error that ended the input.
type keyMsg struct {
	data []byte
	err  error
}

// keyReader delivers the input of a raw-mode terminal one key at a time. A
// single OS read may return many keys (paste, fast typing, slow connection).
//
// The terminal is only read while a caller is waiting for a key, so no
// goroutine is left behind consuming input after a form returns.
type keyReader struct {
	in      *os.File
	buf     []byte // bytes read but not delivered yet
	ch      chan keyMsg
	waiting bool    // a background next() is in progress and owns buf
	held    *keyMsg // key received but not returned yet

	fd         int
	cols, rows int // last known terminal size, 0 if unknown
}

// newKeyReader returns a reader for in. Call close when done with it.
func newKeyReader(in *os.File) *keyReader {
	typeAhead.Lock()
	defer typeAhead.Unlock()
	r := &keyReader{in: in, buf: typeAhead.m[in], ch: make(chan keyMsg, 1), fd: int(in.Fd())}
	r.sizeChanged()
	delete(typeAhead.m, in)
	return r
}

// close saves the undelivered input for the next reader of the same file.
func (r *keyReader) close() {
	if r.waiting || len(r.buf) == 0 {
		return
	}
	typeAhead.Lock()
	defer typeAhead.Unlock()
	typeAhead.m[r.in] = r.buf
}

// next blocks until one complete key is available.
func (r *keyReader) next() ([]byte, error) {
	for {
		if len(r.buf) == 1 && r.buf[0] == byteEsc && inputReady(r.fd, escDelay) {
			rb := make([]byte, 256)
			n, _ := r.in.Read(rb)                      // an error will come again in the next read
			if n > 0 && rb[0] != '[' && rb[0] != 'O' { // another key
				r.buf = rb[:n]
				return []byte{byteEsc}, nil
			}
			r.buf = append(r.buf, rb[:n]...)
		}
		if n := keyLen(r.buf); n > 0 {
			key := r.buf[:n:n]
			r.buf = r.buf[n:]
			return key, nil
		}
		rb := make([]byte, 256)
		n, err := r.in.Read(rb)
		r.buf = append(r.buf, rb[:n]...)
		if err != nil {
			return nil, err
		}
	}
}

// sizeChanged updates the terminal size and reports whether it is different.
func (r *keyReader) sizeChanged() bool {
	cols, rows, err := term.GetSize(r.fd)
	if err != nil { // Windows only reports the size of an output handle
		cols, rows, err = term.GetSize(int(os.Stdout.Fd()))
	}
	if err != nil || cols <= 0 || rows <= 0 || (cols == r.cols && rows == r.rows) {
		return false
	}
	r.cols, r.rows = cols, rows
	return true
}

// wait returns the next key, unless timeout fires or the terminal is resized
// first. In that case the read stays in progress and its key is returned by a
// later wait. A resize is always reported before a key received after it, so
// that the key is processed with the screen in order. A nil timeout never fires.
func (r *keyReader) wait(timeout <-chan time.Time) (keyMsg, waitEvent) {
	for {
		if r.sizeChanged() {
			return keyMsg{}, eventResize
		}
		if r.held != nil {
			msg := *r.held
			r.held = nil
			return msg, eventKey
		}
		if !r.waiting {
			r.waiting = true
			go func() {
				key, err := r.next()
				r.ch <- keyMsg{key, err}
			}()
		}
		select {
		case msg := <-r.ch:
			r.waiting = false
			r.held = &msg
		case <-timeout:
			if r.sizeChanged() {
				return keyMsg{}, eventResize
			}
			return keyMsg{}, eventTimeout
		case <-time.After(resizePoll):
		}
	}
}

// keyLen returns the length in bytes of the first key in b, or 0 if b holds
// only the beginning of one.
func keyLen(b []byte) int {
	if len(b) == 0 {
		return 0
	}
	if b[0] != byteEsc {
		if !utf8.FullRune(b) {
			return 0
		}
		_, size := utf8.DecodeRune(b)
		return size
	}

	// A lone ESC at the end of the input is the Escape key itself: next has
	// already waited for the rest.
	if len(b) == 1 || b[1] == byteEsc || b[1] == byteCtrlC {
		return 1
	}
	switch b[1] {
	case '[': // CSI: parameter bytes followed by one final byte
		if len(b) >= 3 && b[2] == '[' { // Linux console F1–F5: ESC [ [ A
			if len(b) < 4 {
				return 0
			}
			return 4
		}
		for i := 2; i < len(b); i++ {
			switch c := b[i]; {
			case c >= 0x40 && c <= 0x7e:
				return i + 1
			case c < 0x20 || c > 0x7e:
				return i // broken sequence: c starts another key
			}
		}
		return 0
	case 'O': // SS3: one more byte (F1–F4)
		if len(b) >= 3 {
			return 3
		}
		return 2
	default: // Alt + key
		if n := keyLen(b[1:]); n > 0 {
			return 1 + n
		}
		return 0
	}
}
