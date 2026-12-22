package ginput

import (
	"errors"
	"reflect"
	"testing"
)

func TestReadSelectAndBool(t *testing.T) {
	t.Parallel()
	const up, down = "\x1b[A", "\x1b[B"
	tt := newTestTerm(t)
	tt.setRows(5)
	read := func(keys string) (any, error) {
		scr := newScreen()
		s := NewSelect("a", "b", "c").WithPrompt("S: ").WithInput(tt.tty).WithOutput(scr)
		return tt.run(scr, func() (any, error) { return s.Read() }, keys)
	}
	// Without a form there is no other field to go to: up and down also choose.
	if got, err := read(down + down + up + "\r"); err != nil || got != "b" {
		t.Errorf("select: got %v, %v; want b", got, err)
	}
	wantRows(t, "select", nonBlank(tt.screenNow(5).rows), "S: b")
	for key, want := range map[string]error{"\x03": ErrInterrupt, "\x04": ErrEOF} {
		if _, err := read(key); !errors.Is(err, want) {
			t.Errorf("key %q: got %v, want %v", key, err, want)
		}
	}

	scr := newScreen()
	b := NewBool().WithInput(tt.tty).WithOutput(scr)
	if got, err := tt.run(scr, func() (any, error) { return b.Read() }, "y\r"); err != nil || got != true {
		t.Errorf("bool: got %v, %v; want true", got, err)
	}
}

func TestChoiceFieldsInForms(t *testing.T) {
	t.Parallel()
	const right = "\x1b[C"
	tt := newTestTerm(t)
	tt.setRows(10)
	var changes []string
	var screen []string
	f := NewForm().
		Add("name", New(5).WithPrompt("Name: ")).
		AddSelect("size", NewSelect().WithOption("", "Choose").WithOption("s", "Small").WithOption("m", "Medium").WithPrompt("Size: ")).
		AddBool("gift", NewBool().WithPrompt("Gift: "))
	f.OnChange("size", func(_, v string) {
		changes = append(changes, v)
		f.SetValue("gift", "true")
	})
	f.OnSubmit(func(v map[string]string) error {
		if v["size"] == "" {
			return Invalid("size", "Choose a size")
		}
		return nil
	})
	f.OnCtrl('T', func(map[string]string) error {
		screen = nonBlank(tt.screenNow(10).rows)
		return nil
	})
	// Submit without choosing: rejected, and the cursor goes to the list.
	got, err := tt.form(f, "Ana\r\r\r"+right+snapKey+"m\r\r")
	if want := map[string]string{"name": "Ana", "size": "m", "gift": "true"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, %v; want %v", got, err, want)
	}
	if want := []string{"s", "m"}; !reflect.DeepEqual(changes, want) {
		t.Errorf("changes: got %v, want %v", changes, want)
	}
	wantRows(t, "screen", screen, "Name: Ana", "Size: < Small  > 2/3", "Gift: < Yes >", "Choose a size")
	wantRows(t, "final", nonBlank(tt.screenNow(10).rows), "Name: Ana", "Size: Medium", "Gift: Yes")

	mf := NewMultiForm().
		AddPage(NewPage("one").AddSelect("s", NewSelect("a", "b"))).
		AddPage(NewPage("two").AddBool("b", NewBool()))
	all, err := tt.multiForm(mf, right+"\ry\r")
	if want := map[string]map[string]string{"one": {"s": "b"}, "two": {"b": "true"}}; err != nil || !reflect.DeepEqual(all, want) {
		t.Errorf("MultiForm: got %v, %v; want %v", all, err, want)
	}
}
