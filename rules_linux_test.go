package ginput

import (
	"reflect"
	"testing"
)

func TestFormRules(t *testing.T) {
	t.Parallel()
	for name, submitKey := range map[string]byte{"Enter": '\r', "submit key": 19} {
		tt := newTestTerm(t)
		tt.setRows(8)
		submitted := 0
		var screens [][]string
		f := personForm().WithSubmitKey(submitKey).
			WithRules("name", Required().Message("Name?"), MinLen(3)).
			WithRules("age", Pattern(`\d+`).Message("Age?")).
			WithRules("unknown", Required()) // ignored, like the other options by key
		f.OnSubmit(func(v map[string]string) error {
			submitted++
			if v["age"] == "99" {
				return Invalid("age", "Too old")
			}
			return nil
		})
		f.OnCtrl('T', func(map[string]string) error {
			screens = append(screens, nonBlank(tt.screenNow(8).rows))
			return nil
		})
		send := string(submitKey)
		got, err := tt.form(f, "\t"+send+snapKey+ // no name
			"Al\t"+send+snapKey+ // too short
			"ex\tx"+send+snapKey+ // wrong age
			"\x7f99"+send+snapKey+ // the rules are met, but not OnSubmit
			"\x7f\x7f42"+send)
		if want := map[string]string{"name": "Alex", "age": "42"}; err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: got %v, %v; want %v", name, got, err, want)
		}
		if submitted != 2 {
			t.Errorf("%s: OnSubmit called %d times, want 2", name, submitted)
		}
		wantRows(t, name+", required", screens[0], "Name:", "Age:", "FOOTER", "Name?")
		wantRows(t, name+", short", screens[1], "Name: Al", "Age:", "FOOTER", "At least 3 characters are required")
		wantRows(t, name+", pattern", screens[2], "Name: Alex", "Age: x", "FOOTER", "Age?")
		wantRows(t, name+", OnSubmit", screens[3], "Name: Alex", "Age: 99", "FOOTER", "Too old")
		wantRows(t, name+", final", nonBlank(tt.screenNow(8).rows), "Name: Alex", "Age: 42", "FOOTER")
	}
}

func TestMultiFormRules(t *testing.T) {
	t.Parallel()
	tt := newTestTerm(t)
	tt.setRows(12)
	var screen []string
	mf := twoPages()
	mf.GetPage("one").WithRules("x", Required())
	mf.GetPage("two").WithRules("x", MinLen(2)) // same key, another page
	mf.OnCtrl('T', func(map[string]map[string]string) error {
		screen = nonBlank(tt.screenNow(12).rows)
		return nil
	})
	got, err := tt.multiForm(mf, pageDown+"abc\r"+snapKey+"1\r"+"\r")
	want := map[string]map[string]string{"one": {"user": "", "x": "1"}, "two": {"x": "abc"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, %v; want %v", got, err, want)
	}
	wantRows(t, "screen", screen, "HEADER", "Page one", "User:", "X1:", "FOOTER", "This field is required")
}
