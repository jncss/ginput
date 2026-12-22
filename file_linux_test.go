package ginput

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestReadFile(t *testing.T) {
	home := testTree(t)
	tt := newTestTerm(t)
	l := newLiveScreen(tt, 12, 80, "$ command")
	read := func(fi *FileInput) func() (any, error) {
		return tt.start(func(scr *screen) (any, error) {
			return fi.WithPrompt("F: ").WithDir("~/data").WithWidth(12).WithList(4).WithInput(tt.tty).WithOutput(scr).Read()
		})
	}

	finish := read(NewFile().WithExtensions("csv"))
	l.waitRows("open", "$ command", "F: ~/data/  2/6", "     ../", "   > àrea/", "     old/", "     Old2/")
	tt.send("old")
	l.waitRows("filter", "$ command", "F: ~/data/old  1/2", "   > old/", "     Old2/")
	tt.send("\r")
	l.waitRows("folder", "$ command", "F: ~/data/old/  2/2", "     ../", "   > x.csv")
	tt.send("\x1b")
	l.waitRows("closed", "$ command", "F:              ▼")
	tt.send("nope\r")
	l.waitRows("not accepted", "$ command", "F: nope         ▼  The file does not exist")
	tt.send("\x7f")
	l.waitRows("complaint gone", "$ command", "F: nop          ▼")
	tt.send("\x15old/x.c")
	time.Sleep(20 * time.Millisecond)
	tt.send("\x0f") // the missing name is the filter
	l.waitRows("partial name", "$ command", "F: ~/data/old/x.c  1/1", "   > x.csv")
	tt.send("\r")
	if got, err := finish(); err != nil || got != filepath.Join(home, "data", "old", "x.csv") {
		t.Errorf("got %v, %v", got, err)
	}
	l.waitRows("final", "$ command", "F: old/x.csv")

	for keys, want := range map[string]error{"\x03": ErrInterrupt, "\x1b\x03": ErrInterrupt, "\x1b\x04": ErrEOF} {
		finish := read(NewFile())
		for _, k := range strings.SplitAfter(keys, "\x1b") {
			tt.send(k)
			time.Sleep(20 * time.Millisecond)
		}
		if _, err := finish(); !errors.Is(err, want) {
			t.Errorf("%q: got %v, want %v", keys, err, want)
		}
	}
	finish = read(NewFile())
	tt.send("\x1b")
	time.Sleep(20 * time.Millisecond)
	tt.send("\r")
	if got, err := finish(); err != nil || got != "" {
		t.Errorf("empty: got %v, %v", got, err)
	}
}

func TestFileInForms(t *testing.T) {
	home := testTree(t)
	long := "a very long name that does not fit in a narrow terminal.txt"
	if err := os.WriteFile(filepath.Join(home, "data", "old", long), nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, multi := range []bool{false, true} {
		for _, reflow := range []bool{false, true} {
			tt := newTestTerm(t)
			l := newLiveScreen(tt, 14, 80)
			var changes []string
			f := NewForm().
				Add("n", New(5).WithPrompt("N: ")).
				AddFile("f", NewFile().WithPrompt("F: ").WithDir("~/data").WithWidth(10).WithList(5)).
				AddFile("d", NewFolder().WithPrompt("D: ").WithDir("~/data").WithWidth(10)).
				OnChange("f", func(_, v string) { changes = append(changes, v) })
			finish := tt.start(func(scr *screen) (any, error) {
				if !multi {
					return f.WithHeader("H").WithFooter("END").WithInput(tt.tty).WithOutput(scr).Read()
				}
				all, err := NewMultiForm().WithHeader("H").WithFooter("END").AddPage(&Page{key: "p", form: f}).
					WithInput(tt.tty).WithOutput(scr).Read()
				return all["p"], err
			})
			tt.send("\t ")
			l.waitRows("open", "H", "N:", "F: ~/data/  2/7", "     ../", "   > àrea/", "     old/", "     Old2/", "     A.CSV")
			tt.send("old/")
			l.waitRows("folder", "H", "N:", "F: ~/data/old/  2/3", "     ../", "   > "+long, "     x.csv")
			l.resize(14, 24, resizeStyle{reflow: reflow})
			l.waitRows("narrower", "H", "N:", "F: ~/data/old/  2/3", "  ../", "> "+long[:21], "  x.csv")
			tt.send("a very long")
			l.waitRows("long filter", "H", "N:", "F: …ld/a very long  1/1", "> "+long[:21])
			l.resize(14, 80, resizeStyle{reflow: reflow})
			l.waitRows("wider", "H", "N:", "F: ~/data/old/a very long  1/1", "   > "+long)
			// Now the first row of the list does not fit either.
			l.resize(14, 24, resizeStyle{reflow: reflow})
			l.waitRows("narrower again", "H", "N:", "F: …ld/a very long  1/1", "> "+long[:21])
			l.resize(14, 80, resizeStyle{reflow: reflow})
			l.waitRows("wider again", "H", "N:", "F: ~/data/old/a very long  1/1", "   > "+long)
			tt.send("\r")
			l.waitRows("chosen", "H", "N:", "F: rminal.txt ▼", "D:            ▼", "END")
			tt.send("\tnope\r")
			l.waitRows("not accepted", "H", "N:", "F: rminal.txt ▼", "D: nope       ▼", "END", "The folder does not exist")
			tt.send("\x15 old\t") // choose and go to the next field, the first one
			tt.send("x\t\t\r")
			got, err := finish()
			want := map[string]string{"n": "x", "f": filepath.Join(home, "data", "old", long), "d": filepath.Join(home, "data", "old")}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("multi %v: got %v, %v; want %v", multi, got, err, want)
			}
			if want := []string{want["f"]}; !reflect.DeepEqual(changes, want) {
				t.Errorf("multi %v: changes %q, want %q", multi, changes, want)
			}
			l.waitRows("final", "H", "N: x", "F: old/"+long, "D: old", "END")
		}
	}
}
