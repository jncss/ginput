package ginput

import (
	"errors"
	"strings"
	"testing"
)

// callbackForm is the part of the API shared by Form and a MultiForm page.
type callbackForm struct {
	setStatus func(string, int)
	setValue  func(key, val string)
	label     *Label
	on        func(event, key string, fn func())
}

// TestCallbackChangesAreShown checks that whatever a callback changes is on
// screen right after it, in both kinds of form.
func TestCallbackChangesAreShown(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		setup func(callbackForm)
		keys  string
		want  []string
	}{
		"nothing": {func(callbackForm) {}, "x\t", []string{"A: x", "B:", "L: old"}},
		"status from OnExit": {func(f callbackForm) {
			f.on("exit", "a", func() { f.setStatus("left a", 0) })
		}, "x\t", []string{"A: x", "B:", "L: old", "left a"}},
		"status from OnEnter": {func(f callbackForm) {
			f.on("enter", "a", func() { f.setStatus("in a", 0) })
		}, "", []string{"A:", "B:", "L: old", "in a"}},
		"status from OnChange": {func(f callbackForm) {
			f.on("change", "a", func() { f.setStatus("typing", 0) })
		}, "x", []string{"A: x", "B:", "L: old", "typing"}},
		"other field from OnChange": {func(f callbackForm) {
			f.on("change", "a", func() { f.setValue("b", "copy") })
		}, "x", []string{"A: x", "B: copy", "L: old"}},
		"previous field from OnEnter": {func(f callbackForm) {
			f.on("enter", "b", func() { f.setValue("a", "new"); f.setValue("b", "too") })
		}, "x\t", []string{"A: new", "B: too", "L: old"}},
		"shorter value from OnExit": {func(f callbackForm) {
			f.on("exit", "a", func() { f.setValue("a", "z"); f.setValue("b", "1") })
		}, "xxxx\t", []string{"A: z", "B: 1", "L: old"}},
		"label from OnChange": {func(f callbackForm) {
			f.on("change", "a", func() { f.label.Set("new") })
		}, "x", []string{"A: x", "B:", "L: new"}},
		"key handler": {func(f callbackForm) {
			f.on("ctrl", "R", func() { f.setValue("a", ""); f.setValue("b", "r"); f.label.Set("reset"); f.setStatus("done", 0) })
		}, "x\x12", []string{"A:", "B: r", "L: reset", "done"}},
		"function key handler": {func(f callbackForm) {
			f.on("f5", "", func() { f.setValue("b", "f5") })
		}, "x\x1b[15~", []string{"A: x", "B: f5", "L: old"}},
	} {
		build := func() (*Form, *Label) {
			l := NewLabel("L: ", "old")
			return NewForm().Add("a", New(5).WithPrompt("A: ")).Add("b", New(5).WithPrompt("B: ")).AddLabel("l", l), l
		}
		fieldCallback := func(f *Form, event, key string, fn func()) bool {
			switch event {
			case "exit":
				f.OnExit(key, func(string, map[string]string) { fn() })
			case "enter":
				f.OnEnter(key, func(string, map[string]string) { fn() })
			case "change":
				f.OnChange(key, func(string, string) { fn() })
			default:
				return false
			}
			return true
		}

		// The screen is only as tall as the form, so a status line that was not
		// expected would not fit without scrolling.
		const rows = 6
		tt := newTestTerm(t)
		tt.setRows(rows)
		var got []string
		f, label := build()
		c.setup(callbackForm{f.SetStatus, f.SetValue, label, func(event, key string, fn func()) {
			if fieldCallback(f, event, key, fn) {
				return
			}
			handler := func(map[string]string) error { fn(); return nil }
			if event == "ctrl" {
				f.OnCtrl(key[0], handler)
			} else {
				f.OnFn(5, handler)
			}
		}})
		f.OnCtrl('T', func(map[string]string) error { got = nonBlank(tt.screenNow(rows).rows); return nil })
		if _, err := tt.form(f, c.keys+snapKey+"\x03"); !errors.Is(err, ErrInterrupt) {
			t.Fatal(err)
		}
		wantRows(t, "Form, "+name, got, c.want...)

		tt = newTestTerm(t)
		tt.setRows(rows)
		f, label = build()
		mf := NewMultiForm().AddPage(&Page{key: "p", form: f})
		c.setup(callbackForm{mf.SetStatus, func(k, v string) { mf.SetValue("p", k, v) }, label, func(event, key string, fn func()) {
			if fieldCallback(f, event, key, fn) {
				return
			}
			handler := func(map[string]map[string]string) error { fn(); return nil }
			if event == "ctrl" {
				mf.OnCtrl(key[0], handler)
			} else {
				mf.OnFn(5, handler)
			}
		}})
		mf.OnCtrl('T', func(map[string]map[string]string) error { got = nonBlank(tt.screenNow(rows).rows); return nil })
		if _, err := tt.multiForm(mf, c.keys+snapKey+"\x03"); !errors.Is(err, ErrInterrupt) {
			t.Fatal(err)
		}
		wantRows(t, "MultiForm, "+name, got, c.want...)
	}
}

// Changing the text from its own OnChange must not disturb the editing.
func TestUpperCaseWhileTyping(t *testing.T) {
	t.Parallel()
	tt := newTestTerm(t)
	tt.setRows(10)
	f := oneField("k")
	f.OnChange("k", func(_, v string) { f.SetValue("k", strings.ToUpper(v)) })
	var got []string
	f.OnCtrl('T', func(map[string]string) error {
		got = append(got, nonBlank(tt.screenNow(10).rows)...)
		return nil
	})
	values, err := tt.form(f, "ad"+snapKey+"\x1b[Dbc"+snapKey+"\r")
	if err != nil || values["k"] != "ABCD" {
		t.Errorf("got %v, %v; want ABCD", values, err)
	}
	wantRows(t, "screen", got, "AD", "ABCD")
}

func TestMultiFormPageCallbacks(t *testing.T) {
	t.Parallel()
	tt := newTestTerm(t)
	tt.setRows(12)
	mf := NewMultiForm().WithStayOnForm().
		AddPage(NewPage("one").Add("a", New(5).WithPrompt("A: "))).
		AddPage(NewPage("two").Add("b", New(5).WithPrompt("B: ")))
	var got []string
	mf.OnCtrl('T', func(map[string]map[string]string) error {
		got = append(got, strings.Join(nonBlank(tt.screenNow(12).rows), "|"))
		return nil
	})
	mf.GetPage("one").OnExit("a", func(string, map[string]string) { mf.SetStatus("left one", 0) })
	mf.GetPage("two").OnChange("b", func(_, v string) { mf.SetValue("one", "a", v) }) // not visible now
	mf.OnSubmit(func(map[string]map[string]string) error { mf.SetStatus("saved", 0); return nil })
	_, err := tt.multiForm(mf, "x"+pageDown+snapKey+"y"+pageUp+snapKey+pageDown+"\r"+snapKey+"\x03")
	if !errors.Is(err, ErrInterrupt) {
		t.Fatal(err)
	}
	wantRows(t, "screens", got, "B:|left one", "A: y|left one", "A:|saved")
}
