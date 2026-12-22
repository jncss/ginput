package ginput

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

// escForms returns the same form made in each way, with or without WithEscCancel.
func escForms(t *testing.T, tt *testTerm, esc bool) map[string]func(*screen) (any, error) {
	t.Helper()
	fields := func(f *Form) *Form {
		return f.Add("a", New(5).WithPrompt("A: ")).AddSelect("b", NewSelect("x", "y").WithPrompt("B: ").WithList(3))
	}
	const jsonFields = `"fields": [{"key": "a", "prompt": "A: ", "maxLen": 5}, {"key": "b", "type": "select", "prompt": "B: ", "options": ["x", "y"], "listRows": 3}]`
	cancel := `"escCancel": false, `
	if esc {
		cancel = `"escCancel": true, `
	}
	var def FormDef
	if err := json.Unmarshal([]byte("{"+cancel+jsonFields+"}"), &def); err != nil {
		t.Fatal(err)
	}
	return map[string]func(*screen) (any, error){
		"form": func(s *screen) (any, error) {
			f := fields(NewForm()).WithInput(tt.tty).WithOutput(s)
			if esc {
				f.WithEscCancel()
			}
			return f.Read()
		},
		"json": func(s *screen) (any, error) {
			f, err := NewFormFromDef(def)
			if err != nil {
				return nil, err
			}
			return f.WithInput(tt.tty).WithOutput(s).Read()
		},
		"multiform": func(s *screen) (any, error) {
			mf := NewMultiForm().AddPage(&Page{key: "p", form: fields(NewForm())}).WithInput(tt.tty).WithOutput(s)
			if esc {
				mf.WithEscCancel()
			}
			r, err := mf.Read()
			return r["p"], err
		},
		"multiform json": func(s *screen) (any, error) {
			mf, err := NewMultiFormFromJSON([]byte("{" + cancel + `"pages": [{"key": "p", ` + jsonFields + `}]}`))
			if err != nil {
				return nil, err
			}
			r, err := mf.WithInput(tt.tty).WithOutput(s).Read()
			return r["p"], err
		},
	}
}

func TestEscCancel(t *testing.T) {
	t.Parallel()
	for _, esc := range []bool{false, true} {
		tt := newTestTerm(t)
		tt.setRows(12)
		for name, read := range escForms(t, tt, esc) {
			run := func(keys ...string) (map[string]string, error) {
				scr := newScreen()
				v, err := tt.run(scr, func() (any, error) { return read(scr) }, keys...)
				m, _ := v.(map[string]string)
				return m, err
			}
			keys := []string{"h", "\x1b"}
			if !esc {
				keys = append(keys, "i", "\r", "\r")
			}
			v, err := run(keys...)
			if esc && !errors.Is(err, ErrInterrupt) || !esc && (err != nil || v["a"] != "hi") {
				t.Errorf("%s, cancel %v: Esc gave %v, %v", name, esc, v, err)
			}
			// With the list open, Esc only closes it.
			if v, err := run("h\r", " ", "\x1b[B", "\x1b", "\r"); err != nil || v["a"] != "h" || v["b"] != "x" {
				t.Errorf("%s, cancel %v: Esc in the list gave %v, %v", name, esc, v, err)
			}
			if _, err := run("\x03"); !errors.Is(err, ErrInterrupt) {
				t.Errorf("%s, cancel %v: Ctrl-C gave %v", name, esc, err)
			}
		}
	}
}

// An arrow that arrives in two parts is not Escape.
func TestSplitSequence(t *testing.T) {
	t.Parallel()
	tt := newTestTerm(t)
	tt.setRows(12)
	for _, parts := range [][]string{{"\x1b", "[D"}, {"\x1b", "[", "D"}, {"\x1b[", "D"}} {
		scr := newScreen()
		f := NewForm().Add("a", New(5).WithPrompt("A: ")).WithEscCancel().WithInput(tt.tty).WithOutput(scr)
		keys := append(append([]string{"ac"}, parts...), "b\r") // run waits 20 ms between them
		v, err := tt.run(scr, func() (any, error) { return f.Read() }, keys...)
		if m, _ := v.(map[string]string); err != nil || m["a"] != "abc" {
			t.Errorf("%q: got %v, %v; want abc", parts, v, err)
		}
	}
}

// After cancelling with Esc, nobody goes on reading the terminal.
func TestEscLeavesNoReader(t *testing.T) {
	t.Parallel()
	tt := newTestTerm(t)
	tt.setRows(12)
	for i := 0; i < 3; i++ {
		scr := newScreen()
		f := NewForm().Add("a", New(5).WithPrompt("A: ")).WithEscCancel().WithInput(tt.tty).WithOutput(scr)
		if _, err := tt.run(scr, func() (any, error) { return f.Read() }, "\x1b"); !errors.Is(err, ErrInterrupt) {
			t.Fatalf("got %v", err)
		}
		tt.send("x\n")
		time.Sleep(20 * time.Millisecond)
		b := make([]byte, 10)
		got := make(chan string, 1)
		go func() { n, _ := tt.tty.Read(b); got <- string(b[:n]) }()
		select {
		case s := <-got:
			if s != "x\n" {
				t.Errorf("read %q, want what was typed after the form", s)
			}
		case <-time.After(testTimeout):
			t.Fatal("somebody else has read what was typed after the form")
		}
	}
}
