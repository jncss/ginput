//go:build linux || darwin || netbsd || openbsd

package ginput

import (
	"os"
	"testing"
	"time"
)

func TestInputReady(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	fd := int(r.Fd())
	start := time.Now()
	if inputReady(fd, 30*time.Millisecond) {
		t.Error("ready without any input")
	}
	if d := time.Since(start); d < 25*time.Millisecond {
		t.Errorf("waited only %v", d)
	}
	go func() {
		time.Sleep(20 * time.Millisecond)
		w.WriteString("x")
	}()
	if !inputReady(fd, 5*time.Second) {
		t.Error("not ready after writing")
	}
	b := make([]byte, 2)
	if n, _ := r.Read(b); n != 1 { // it was not read before
		t.Errorf("read %d bytes, want 1", n)
	}
	if inputReady(-1, time.Millisecond) || inputReady(1<<20, time.Millisecond) {
		t.Error("ready with a wrong descriptor")
	}
}
