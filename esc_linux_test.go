package ginput

import (
	"encoding/json"
	"errors"
	"strings"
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

const discardQuestion = "There are changes: press Esc again to discard them"

func TestEscConfirm(t *testing.T) {
	t.Parallel()
	tt := newTestTerm(t)
	tt.setRows(14)
	date := func() *DateInput { return NewDate("DD/MM/YYYY").WithPrompt("D: ") }
	fields := func(f *Form) *Form {
		f.Add("a", New(9).WithPrompt("A: ").WithDefault("one")).AddDate("d", date()).Add("auto", New(9).WithPrompt("X: "))
		f.OnEnter("d", func(string, map[string]string) { f.SetValue("auto", "filled") })
		return f
	}
	const jsonPage = `"fields": [{"key": "a", "prompt": "A: ", "maxLen": 9, "default": "one"}, {"key": "d", "type": "date", "format": "DD/MM/YYYY", "prompt": "D: "}, {"key": "auto", "prompt": "X: ", "maxLen": 9}]`
	forms := map[string]func(*screen) (any, error){
		"form": func(s *screen) (any, error) {
			return fields(NewForm()).WithEscConfirm().WithInput(tt.tty).WithOutput(s).Read()
		},
		"multiform": func(s *screen) (any, error) {
			mf := NewMultiForm().AddPage(&Page{key: "p", form: fields(NewForm())}).
				AddPage(&Page{key: "q", form: NewForm().Add("z", New(3).WithPrompt("Z: "))})
			r, err := mf.WithEscConfirm().WithInput(tt.tty).WithOutput(s).Read()
			return r["p"], err
		},
		"json": func(s *screen) (any, error) {
			f, err := NewFormFromJSON([]byte(`{"escConfirm": true, ` + jsonPage + `}`))
			if err != nil {
				return nil, err
			}
			return f.WithInput(tt.tty).WithOutput(s).Read()
		},
		"multiform json": func(s *screen) (any, error) {
			mf, err := NewMultiFormFromJSON([]byte(`{"escConfirm": true, "pages": [{"key": "p", ` + jsonPage + `}, {"key": "q", "fields": [{"key": "z", "prompt": "Z: ", "maxLen": 3}]}]}`))
			if err != nil {
				return nil, err
			}
			r, err := mf.WithInput(tt.tty).WithOutput(s).Read()
			return r["p"], err
		},
	}
	const esc, pageDown = "\x1b", "\x1b[6~"
	for name, read := range forms {
		for _, c := range []struct {
			what string
			keys []string
			asks int
			a    string // what is submitted; empty = the form is cancelled
		}{
			{"nothing changed", []string{esc}, 0, ""},
			{"only moving", []string{"\t", "\t", esc}, 0, ""}, // OnEnter writes in the last field
			{"left as it was", []string{"x", "\x7f", esc}, 0, ""},
			{"changed", []string{"x", esc, esc}, 1, ""},
			{"incomplete date", []string{"\t", "3", esc, esc}, 1, ""},
			{"asked again", []string{"x", esc, "y", esc, esc}, 2, ""},
			{"Ctrl-C", []string{"x", "\x03"}, 0, ""},
			{"Ctrl-C to the question", []string{"x", esc, "\x03"}, 1, ""},
			{"going on", []string{"x", esc, "y", "\r", "\r", "\r"}, 1, "onexy"},
		} {
			keys := c.keys
			if c.a != "" && (name == "multiform" || name == "multiform json") {
				keys = append(append([]string{}, keys...), "\r") // the second page
			}
			scr := newScreen()
			v, err := tt.run(scr, func() (any, error) { return read(scr) }, keys...)
			m, _ := v.(map[string]string)
			if c.a == "" && !errors.Is(err, ErrInterrupt) || c.a != "" && (err != nil || m["a"] != c.a) {
				t.Errorf("%s, %s: got %v, %v", name, c.what, v, err)
			}
			if n := strings.Count(tt.output(), discardQuestion); n != c.asks {
				t.Errorf("%s, %s: asked %d times, want %d", name, c.what, n, c.asks)
			}
			if rows := strings.Join(nonBlank(tt.screenNow(14).rows), "\n"); strings.Contains(rows, discardQuestion) {
				t.Errorf("%s, %s: the question is still there at the end:\n%s", name, c.what, rows)
			}
		}
		// A change in a page that is not visible.
		if name == "multiform" {
			scr := newScreen()
			_, err := tt.run(scr, func() (any, error) { return read(scr) }, "x", pageDown, esc, esc)
			if n := strings.Count(tt.output(), discardQuestion); !errors.Is(err, ErrInterrupt) || n != 1 {
				t.Errorf("change in the other page: %v, asked %d times", err, n)
			}
		}
	}
}

// The question replaces the message that there was, and then it comes back.
func TestEscConfirmStatus(t *testing.T) {
	t.Parallel()
	tt := newTestTerm(t)
	tt.setRows(8)
	scr := newScreen()
	var seen [][]string
	f := NewForm().Add("a", New(9).WithPrompt("A: ")).WithInput(tt.tty).WithOutput(scr).
		WithMessages(Messages{Discard: "Segur?"}).WithEscConfirm()
	f.OnEnter("a", func(string, map[string]string) { f.SetStatus("Some help", 0) })
	f.OnCtrl('T', func(map[string]string) error { return nil })
	tt.scr.Store(scr)
	done := make(chan error, 1)
	go func() { _, err := f.Read(); done <- err }()
	<-scr.drawn
	for _, k := range []string{"x", "\x1b", "\x14", "\x1b"} {
		tt.send(k)
		time.Sleep(120 * time.Millisecond)
		seen = append(seen, nonBlank(tt.screenNow(8).rows))
	}
	tt.send("\x1b")
	if err := <-done; !errors.Is(err, ErrInterrupt) {
		t.Errorf("got %v", err)
	}
	for i, want := range []string{"Some help", "Segur?", "Some help", "Segur?"} {
		if rows := seen[i]; len(rows) != 2 || rows[0] != "A: x" || rows[1] != want {
			t.Errorf("step %d: %q, want the message %q", i, rows, want)
		}
	}
}

// After each submit of a form that stays there are no changes to lose.
func TestEscConfirmStay(t *testing.T) {
	t.Parallel()
	tt := newTestTerm(t)
	tt.setRows(8)
	for name, read := range map[string]func(*screen) error{
		"form": func(s *screen) error {
			f := NewForm().Add("a", New(9).WithPrompt("A: ")).Add("b", New(9).WithPrompt("B: ")).WithStayOnForm("a")
			f.SetValue("a", "first") // the same
			_, err := f.WithEscConfirm().WithInput(tt.tty).WithOutput(s).Read()
			return err
		},
		"multiform": func(s *screen) error {
			p := &Page{key: "p", form: NewForm().Add("a", New(9).WithPrompt("A: ")).Add("b", New(9).WithPrompt("B: "))}
			mf := NewMultiForm().AddPage(p).WithStayOnForm().WithEscConfirm().WithInput(tt.tty).WithOutput(s)
			mf.SetValue("p", "b", "first") // only for the first submit
			_, err := mf.Read()
			return err
		},
	} {
		scr := newScreen()
		_, err := tt.run(scr, func() (any, error) { return nil, read(scr) }, "x\r", "y\r", "\x1b")
		if !errors.Is(err, ErrInterrupt) || strings.Contains(tt.output(), discardQuestion) {
			t.Errorf("%s: %v, output %q", name, err, tt.output())
		}
	}
}
