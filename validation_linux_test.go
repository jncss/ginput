package ginput

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"testing"
)

func personForm() *Form {
	return NewForm().
		Add("name", New(10).WithPrompt("Name: ")).
		Add("age", New(10).WithPrompt("Age: ")).
		WithFooter("FOOTER")
}

func checkAge(v map[string]string) error {
	if _, err := strconv.Atoi(v["age"]); err != nil {
		return Invalid("age", "Age must be a number")
	}
	return nil
}

func TestInvalidKeepsFormOpen(t *testing.T) {
	t.Parallel()
	want := map[string]string{"name": "Ana", "age": "42"}
	for name, setup := range map[string]func(*Form) []string{
		"enter":         func(f *Form) []string { return []string{"Ana\r", "x\r", "\x7f42\r"} },
		"submit key":    func(f *Form) []string { f.WithSubmitKey(19); return []string{"Ana\t", "x\x13", "\x7f42\x13"} },
		"focus moves":   func(f *Form) []string { f.WithSubmitKey(19); return []string{"Ana\x13", "42\x13"} },
		"status in use": func(f *Form) []string { f.SetStatus("hi", 0); return []string{"Ana\r", "x\r", "\x7f42\r"} },
	} {
		tt := newTestTerm(t)
		f := personForm().OnSubmit(checkAge)
		if got, err := tt.form(f, setup(f)...); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, %v; want %v", name, got, err, want)
		}
	}
}

func TestInvalidScreen(t *testing.T) {
	t.Parallel()
	tt := newTestTerm(t)
	f := personForm().OnSubmit(checkAge)
	f.OnEnter("age", func(string, map[string]string) {
		if f.hasStatus {
			f.SetStatus("hint", 0) // must not hide the validation message
		}
	})
	f.WithSubmitKey(19)
	if _, err := tt.form(f, "Ana\x13", "x\x03"); !errors.Is(err, ErrInterrupt) {
		t.Fatal(err)
	}
	checkScreen(t, tt.output(), 20, "Name: Ana", "Age: x", "FOOTER", "Age must be a number")

	// Once the form is accepted the message is gone.
	tt = newTestTerm(t)
	if _, err := tt.form(personForm().OnSubmit(checkAge), "Ana\r", "x\r", "\x7f7\r"); err != nil {
		t.Fatal(err)
	}
	checkScreen(t, tt.output(), 20, "Name: Ana", "Age: 7", "FOOTER")
}

func TestInvalidShowsValuesSetByCallback(t *testing.T) {
	t.Parallel()
	tt := newTestTerm(t)
	f := personForm()
	f.OnSubmit(func(map[string]string) error {
		f.SetValue("name", "")
		return fmt.Errorf("wrapped: %w", Invalid("name", "Try again"))
	})
	if _, err := tt.form(f, "Ana\r", "5\r", "Eva\x03"); !errors.Is(err, ErrInterrupt) {
		t.Fatal(err)
	}
	checkScreen(t, tt.output(), 20, "Name: Eva", "Age: 5", "FOOTER", "Try again")
}

func TestInvalidWithStayOnForm(t *testing.T) {
	t.Parallel()
	tt := newTestTerm(t)
	var accepted []string
	f := personForm().WithStayOnForm("age").Focus("age")
	f.OnSubmit(func(v map[string]string) error {
		if err := checkAge(v); err != nil {
			return err
		}
		accepted = append(accepted, v["name"]+v["age"])
		return nil
	})
	if _, err := tt.form(f, "Ana\r", "x\r", "\x7f1\r", "2\r", "\x03"); !errors.Is(err, ErrInterrupt) {
		t.Fatal(err)
	}
	if want := []string{"Ana1", "Ana2"}; !reflect.DeepEqual(accepted, want) {
		t.Errorf("accepted %v, want %v", accepted, want)
	}
}

func TestOtherSubmitErrorsStillClose(t *testing.T) {
	t.Parallel()
	fatal := errors.New("fatal")
	tt := newTestTerm(t)
	f := oneField("k").OnSubmit(func(map[string]string) error { return fatal })
	if _, err := tt.form(f, "a\r"); err != fatal {
		t.Errorf("Form: got %v", err)
	}
	mf := NewMultiForm().AddPage(NewPage("p").Add("k", New(5))).
		OnSubmit(func(map[string]map[string]string) error { return fatal })
	if _, err := tt.multiForm(mf, "a\r"); err != fatal {
		t.Errorf("MultiForm: got %v", err)
	}
}

// twoPages has a field "x" on both pages, and "user" only on the first.
func twoPages() *MultiForm {
	return NewMultiForm().WithHeader("HEADER").WithFooter("FOOTER").
		AddPage(NewPage("one").WithPageHeader("Page one").
			Add("user", New(10).WithPrompt("User: ")).Add("x", New(10).WithPrompt("X1: "))).
		AddPage(NewPage("two").Add("x", New(10).WithPrompt("X2: ")))
}

func TestMultiFormInvalid(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		err  error
		want map[string]map[string]string // after typing "!" where the focus landed
	}{
		"other page":        {Invalid("user", "m"), map[string]map[string]string{"one": {"user": "a!", "x": "b"}, "two": {"x": "c"}}},
		"current first":     {Invalid("x", "m"), map[string]map[string]string{"one": {"user": "a", "x": "b"}, "two": {"x": "c!"}}},
		"explicit page":     {InvalidPage("one", "x", "m"), map[string]map[string]string{"one": {"user": "a", "x": "b!"}, "two": {"x": "c"}}},
		"page, no field":    {InvalidPage("one", "", "m"), map[string]map[string]string{"one": {"user": "a!", "x": "b"}, "two": {"x": "c"}}},
		"unknown field":     {Invalid("nope", "m"), map[string]map[string]string{"one": {"user": "a", "x": "b"}, "two": {"x": "c!"}}},
		"unknown page":      {InvalidPage("nope", "x", "m"), map[string]map[string]string{"one": {"user": "a", "x": "b"}, "two": {"x": "c!"}}},
		"no field, no text": {Invalid("", ""), map[string]map[string]string{"one": {"user": "a", "x": "b"}, "two": {"x": "c!"}}},
	} {
		tt := newTestTerm(t)
		calls := 0
		mf := twoPages().WithSubmitKey(19)
		mf.OnSubmit(func(map[string]map[string]string) error {
			if calls++; calls == 1 {
				return c.err
			}
			return nil
		})
		got, err := tt.multiForm(mf, "a\tb\x1b[6~c\x13", "!\x13")
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, %v; want %v", name, got, err, c.want)
		}
	}
}

func TestMultiFormInvalidScreen(t *testing.T) {
	t.Parallel()
	for _, hints := range []bool{false, true} {
		tt := newTestTerm(t)
		mf := twoPages()
		if hints { // must not hide the validation message
			mf.OnPageChange(func(string, map[string]map[string]string) { mf.SetStatus("hint", 0) })
		}
		mf.OnSubmit(func(map[string]map[string]string) error {
			mf.SetValue("one", "user", "")
			return Invalid("user", "User is taken")
		})
		if _, err := tt.multiForm(mf, "a\rb\rc\r", "new\x03"); !errors.Is(err, ErrInterrupt) {
			t.Fatal(err)
		}
		checkScreen(t, tt.output(), 20, "HEADER", "Page one", "User: new", "X1: b", "FOOTER", "User is taken")
	}
}

// Enter used to ignore the field given to Focus; only a custom key obeyed it.
func TestMultiFormStayFocus(t *testing.T) {
	t.Parallel()
	for key, submitKey := range map[string]byte{"\r": '\r', "\x13": 19} {
		tt := newTestTerm(t)
		var last map[string]map[string]string
		mf := NewMultiForm().AddPage(NewPage("p").Add("a", New(5)).Add("b", New(5))).
			WithStayOnForm().Focus("p", "b").WithSubmitKey(submitKey)
		mf.OnSubmit(func(v map[string]map[string]string) error { last = v; return nil })
		if _, err := tt.multiForm(mf, "1\t2"+key, "Z"+key, "\x03"); !errors.Is(err, ErrInterrupt) {
			t.Fatal(err)
		}
		if want := (map[string]map[string]string{"p": {"a": "", "b": "Z"}}); !reflect.DeepEqual(last, want) {
			t.Errorf("submit key %q: got %v, want %v", key, last, want)
		}
	}
}
