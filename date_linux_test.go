package ginput

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestReadDate(t *testing.T) {
	t.Parallel()
	tt := newTestTerm(t)
	tt.setRows(5)
	read := func(keys string) (any, error) {
		scr := newScreen()
		d := NewDate("DD/MM/YYYY").WithPrompt("Date: ").WithMax(day("2026-12-31")).WithInput(tt.tty).WithOutput(scr)
		return tt.run(scr, func() (any, error) { return d.Read() }, keys)
	}
	for _, c := range []struct {
		keys, row string
		want      time.Time
	}{
		{"3/12/2026\r", "Date: 03/12/2026", day("2026-12-03")},
		{"31/12/2026\r", "Date: 31/12/2026", day("2026-12-31")}, // pasted
		{"\r", "Date:", time.Time{}},
		{"30022026\r" + "28\r", "Date: 28/02/2026", day("2026-02-28")}, // not accepted at first
		{"01012027\r" + "\x15\r", "Date:", time.Time{}},
	} {
		if got, err := read(c.keys); err != nil || got != c.want {
			t.Errorf("%q: got %v, %v; want %v", c.keys, got, err, c.want)
		}
		wantRows(t, c.keys, nonBlank(tt.screenNow(5).rows), c.row)
	}
	// The complaint is shown next to the field until the next key.
	for keys, row := range map[string]string{
		"30022026\r\x03":       "Date: 30/02/2026",
		"30022026\r\r\x15\x04": "Date: DD/MM/YYYY",
	} {
		want := ErrInterrupt
		if keys[len(keys)-1] == 4 {
			want = ErrEOF
		}
		if _, err := read(keys); !errors.Is(err, want) {
			t.Errorf("%q: got %v, want %v", keys, err, want)
		}
		wantRows(t, keys, nonBlank(tt.screenNow(5).rows), row)
		if want := "  Invalid date (DD/MM/YYYY)"; !strings.Contains(tt.output(), want) {
			t.Errorf("%q: %q not shown", keys, want)
		}
	}
	// Ctrl-D does nothing if there is something typed.
	if got, err := read("1\x04/1/2026\r"); err != nil || got != day("2026-01-01") {
		t.Errorf("Ctrl-D: got %v, %v", got, err)
	}
}

func TestDateFieldsInForms(t *testing.T) {
	t.Parallel()
	for name, submitKey := range map[string]byte{"Enter": '\r', "submit key": 19} {
		tt := newTestTerm(t)
		tt.setRows(8)
		send := string(submitKey)
		var changes []string
		var screens [][]string
		submitted := 0
		f := NewForm().WithSubmitKey(submitKey).
			AddDate("from", NewDate("DD/MM/YYYY").WithPrompt("From: ")).
			AddDate("to", NewDate("YYYY-MM-DD").WithPrompt("To: ")).
			WithRules("from", Required())
		f.OnChange("to", func(_, v string) { changes = append(changes, v) })
		f.OnSubmit(func(v map[string]string) error {
			submitted++
			if v["to"] != "" && v["to"] < v["from"] {
				return Invalid("to", "Too early")
			}
			return nil
		})
		f.OnCtrl('T', func(map[string]string) error {
			screens = append(screens, nonBlank(tt.screenNow(8).rows))
			return nil
		})
		got, err := tt.form(f, "\t"+send+snapKey+ // required; goes to from
			"30/2/2026\t"+send+snapKey+ // does not exist
			"3/\t2026-1-5"+send+snapKey+ // rejected by OnSubmit
			"\x152026-2-3"+send)
		if want := map[string]string{"from": "2026-02-03", "to": "2026-02-03"}; err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: got %v, %v; want %v", name, got, err, want)
		}
		if submitted != 2 {
			t.Errorf("%s: OnSubmit called %d times, want 2", name, submitted)
		}
		if len(changes) == 0 && submitKey == '\r' {
			t.Errorf("%s: no changes", name)
		}
		wantRows(t, name+", required", screens[0], "From: DD/MM/YYYY", "To: YYYY-MM-DD", "This field is required")
		wantRows(t, name+", invalid", screens[1], "From: 30/02/2026", "To: YYYY-MM-DD", "Invalid date (DD/MM/YYYY)")
		wantRows(t, name+", OnSubmit", screens[2], "From: 03/02/2026", "To: 2026-01-05", "Too early")
		wantRows(t, name+", final", nonBlank(tt.screenNow(8).rows), "From: 03/02/2026", "To: 2026-02-03")
	}

	tt := newTestTerm(t)
	mf := NewMultiForm().
		AddPage(NewPage("one").AddDate("d", NewDate("DD/MM/YYYY"))).
		AddPage(NewPage("two").Add("x", New(5)))
	// The date of the first page is incomplete: the form goes back to it.
	all, err := tt.multiForm(mf, "1/2/"+pageDown+"a\r"+"2026\r"+"\r")
	if want := map[string]map[string]string{"one": {"d": "2026-02-01"}, "two": {"x": "a"}}; err != nil || !reflect.DeepEqual(all, want) {
		t.Errorf("MultiForm: got %v, %v; want %v", all, err, want)
	}
}
