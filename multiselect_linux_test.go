package ginput

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestReadMultiSelect(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		keys []string // sent one by one
		want []string
		err  error
		row  string
	}{
		{[]string{"\r"}, []string{"b"}, nil, "P: b"},
		{[]string{" \r"}, nil, nil, "P:"},
		{[]string{"a c \t"}, []string{"a", "b", "c"}, nil, "P: a, b, c"}, // there is no other field
		{[]string{"a \x1b", "\r"}, []string{"b"}, nil, "P: b"},           // Esc undoes the marks
		{[]string{"a \x1b", "c", " \r"}, []string{"b", "c"}, nil, "P: b, c"},
		{[]string{"\x03"}, nil, ErrInterrupt, ""},
		{[]string{" \r"}, nil, nil, "P:"},
	} {
		tt := newTestTerm(t)
		l := newLiveScreen(tt, 10, 80, "$ command")
		finish := tt.start(func(scr *screen) (any, error) {
			return NewMultiSelect("a", "b", "c", "d").WithDefault("b").WithPrompt("P: ").WithList(3).WithInput(tt.tty).WithOutput(scr).Read()
		})
		l.waitRows("open", "$ command", "P: <            > 2/4  [x] 1", "     [ ] a", "   > [x] b", "     [ ] c")
		for _, k := range c.keys {
			tt.send(k)
			time.Sleep(20 * time.Millisecond)
		}
		got, err := finish()
		if !errors.Is(err, c.err) || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %v, %v; want %v, %v", c.keys, got, err, c.want, c.err)
		}
		if c.err == nil {
			l.waitRows("final", "$ command", c.row)
		}
	}
}

func TestMultiSelectInForms(t *testing.T) {
	t.Parallel()
	for _, multi := range []bool{false, true} {
		tt := newTestTerm(t)
		l := newLiveScreen(tt, 12, 80)
		var changes []string
		f := NewForm().
			Add("n", New(5).WithPrompt("N: ")).
			AddMultiSelect("m", NewMultiSelect("Wifi", "Pool", "Parking").WithPrompt("M: ").WithList(2)).
			WithRules("m", Required()).
			OnChange("m", func(_, v string) { changes = append(changes, v) })
		finish := tt.start(func(scr *screen) (any, error) {
			if !multi {
				return f.WithHeader("H").WithFooter("END").WithInput(tt.tty).WithOutput(scr).Read()
			}
			all, err := NewMultiForm().WithHeader("H").WithFooter("END").AddPage(&Page{key: "p", form: f}).
				WithInput(tt.tty).WithOutput(scr).Read()
			return all["p"], err
		})
		tt.send("\t\r")
		l.waitRows("required", "H", "N:", "M: <                     > 0/3 ▼", "END", "This field is required")
		tt.send("p")
		l.waitRows("open", "H", "N:", "M: < p                   > 1/2  [x] 0", "   > [ ] Pool", "     [ ] Parking")
		tt.send("\x01")
		l.waitRows("all", "H", "N:", "M: < p                   > 1/2  [x] 2", "   > [x] Pool", "     [x] Parking")
		l.resize(6, 16, resizeStyle{reflow: true})
		// The form itself does not fit: the list needs all the rows.
		l.waitRows("small", "M: < p         2", "   > [x] Pool", "     [x] Parking")
		l.resize(12, 80, resizeStyle{reflow: true})
		l.waitRows("large", "H", "N:", "M: < p                   > 1/2  [x] 2", "   > [x] Pool", "     [x] Parking")
		tt.send("\r")
		l.waitRows("accepted", "H", "N:", "M: < Pool, Parking       > 2/3 ▼", "END", "This field is required")
		tt.send("pool \tx\t\r") // unmark one, and go to the first field
		got, err := finish()
		if want := map[string]string{"n": "x", "m": "Parking"}; err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("multi %v: got %v, %v; want %v", multi, got, err, want)
		}
		if want := []string{"Pool,Parking", "Parking"}; !reflect.DeepEqual(changes, want) {
			t.Errorf("multi %v: changes %q, want %q", multi, changes, want)
		}
		l.waitRows("final", "H", "N: x", "M: Parking", "END")
	}
}
