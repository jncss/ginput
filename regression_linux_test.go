package ginput

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func (tt *testTerm) text(inp *Input, keys ...string) string {
	tt.t.Helper()
	scr := newScreen()
	inp.WithInput(tt.tty).WithOutput(scr)
	v, err := tt.run(scr, func() (any, error) { return inp.Read() }, keys...)
	if err != nil {
		tt.t.Fatal(err)
	}
	return v.(string)
}

func (tt *testTerm) numeric(n *NumericInput, keys ...string) string {
	tt.t.Helper()
	scr := newScreen()
	n.WithInput(tt.tty).WithOutput(scr)
	v, err := tt.run(scr, func() (any, error) { return n.Read() }, keys...)
	if err != nil {
		tt.t.Fatal(err)
	}
	return v.(string)
}

func (tt *testTerm) form(f *Form, keys ...string) (map[string]string, error) {
	tt.t.Helper()
	scr := newScreen()
	f.WithInput(tt.tty).WithOutput(scr)
	v, err := tt.run(scr, func() (any, error) { return f.Read() }, keys...)
	return v.(map[string]string), err
}

func (tt *testTerm) multiForm(mf *MultiForm, keys ...string) (map[string]map[string]string, error) {
	tt.t.Helper()
	scr := newScreen()
	mf.in, mf.out = tt.tty, scr
	v, err := tt.run(scr, func() (any, error) { return mf.Read() }, keys...)
	return v.(map[string]map[string]string), err
}

func oneField(key string) *Form {
	return NewForm().Add(key, New(10))
}

func typed(s string) []string { return strings.Split(s, "") }

// Bug 1: a finished form kept reading and stole keys from the next one.
func TestConsecutiveFormsKeepAllKeys(t *testing.T) {
	t.Parallel()
	tt := newTestTerm(t)
	for _, want := range []string{"abc", "xyz", "123"} {
		got, err := tt.form(oneField("k"), typed(want+"\r")...)
		if err != nil || got["k"] != want {
			t.Fatalf("got %v, %v; want %q", got, err, want)
		}
	}
}

func TestConsecutiveMultiFormsKeepAllKeys(t *testing.T) {
	t.Parallel()
	tt := newTestTerm(t)
	for _, want := range []string{"abc", "xyz"} {
		mf := NewMultiForm().AddPage(NewPage("p").Add("k", New(10)))
		got, err := tt.multiForm(mf, typed(want+"\r")...)
		if err != nil || got["p"]["k"] != want {
			t.Fatalf("got %v, %v; want %q", got, err, want)
		}
	}
}

// Input that arrives together with the final Enter belongs to the next Read.
func TestTypeAheadReachesNextRead(t *testing.T) {
	t.Parallel()
	tt := newTestTerm(t)
	if got, err := tt.form(oneField("k"), "abc\rxyz\r42\r"); err != nil || got["k"] != "abc" {
		t.Fatalf("first form: %v, %v", got, err)
	}
	if got := tt.text(New(10)); got != "xyz" {
		t.Fatalf("second read: got %q, want xyz", got)
	}
	if got := tt.numeric(NewNumeric(5, 0)); got != "42" {
		t.Fatalf("third read: got %q, want 42", got)
	}
}

// Bug 2: only the first character of a paste was used.
func TestPaste(t *testing.T) {
	t.Parallel()
	tt := newTestTerm(t)
	long := strings.Repeat("àé€😀x", 100) // larger than one OS read
	for _, want := range []string{"hello", "canço €", long} {
		if got := tt.text(New(1000), want, "\r"); got != want {
			t.Errorf("text: got %q, want %q", got, want)
		}
	}
	if got := tt.numeric(NewNumeric(6, 2), "12345", "\r"); got != "123.45" {
		t.Errorf("numeric: got %q, want 123.45", got)
	}
	f := NewForm().Add("a", New(10)).AddNumeric("b", NewNumeric(5, 0))
	got, err := tt.form(f, "one\t27\r")
	if want := map[string]string{"a": "one", "b": "27"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("form: got %v, %v; want %v", got, err, want)
	}
}

// Bug 3: a minus sign typed before the digits was lost.
func TestNumericSignBeforeDigits(t *testing.T) {
	t.Parallel()
	tt := newTestTerm(t)
	for keys, want := range map[string]string{
		"-5":          "-5",
		"5-":          "-5",
		"--5":         "5",
		"-":           "0",
		"-5\x7f6":     "-6", // Backspace removes the digit first…
		"-5\x7f\x7f6": "6",  // …and then the sign
		"-5\x156":     "6",  // Ctrl-U
	} {
		if got := tt.numeric(NewNumeric(4, 0).WithNegative(), typed(keys+"\r")...); got != want {
			t.Errorf("keys %q: got %q, want %q", keys, got, want)
		}
	}
	if got := tt.numeric(NewNumeric(4, 0), typed("-5\r")...); got != "5" {
		t.Errorf("without WithNegative: got %q, want 5", got)
	}
}

// Bug 4: large values overflowed int64.
func TestNumericDoesNotOverflow(t *testing.T) {
	t.Parallel()
	tt := newTestTerm(t)
	nines := strings.Repeat("9", 25)
	for _, c := range []struct {
		ints, decs int
		def, want  string
	}{
		{18, 0, "", nines[:18]},
		{16, 2, "", nines[:16] + ".99"},
		{18, 2, "", nines[:16] + ".99"},
		{40, 0, "", nines[:18]},
		{1, 40, "", "9." + nines[:17]},
		{18, 2, nines, nines[:16] + ".99"},
		{3, 2, "123.456", "123.45"},
	} {
		keys := typed(nines + "\r")
		if c.def != "" {
			keys = []string{"\r"}
		}
		if got := tt.numeric(NewNumeric(c.ints, c.decs).WithDefault(c.def), keys...); got != c.want {
			t.Errorf("NewNumeric(%d, %d) default %q: got %q, want %q", c.ints, c.decs, c.def, got, c.want)
		}
	}
}

// Bug 5: a form with only labels ignored every key, including Ctrl-C.
func TestLabelOnlyFormCanBeClosed(t *testing.T) {
	t.Parallel()
	for key, want := range map[string]error{
		"\x03": ErrInterrupt,
		"\x04": ErrEOF,
		"\r":   nil,
	} {
		tt := newTestTerm(t)
		f := NewForm().AddLabel("l", NewLabel("Info: ", "text")).AddSeparator()
		if _, err := tt.form(f, key); !errors.Is(err, want) {
			t.Errorf("key %q: got %v, want %v", key, err, want)
		}
	}
}

// Bug 6: showing a page without entries panicked.
func TestMultiFormEmptyPage(t *testing.T) {
	t.Parallel()
	const pageDown = "\x1b[6~"
	page := func() *Page { return NewPage("full").Add("k", New(5)) }
	want := map[string]map[string]string{"full": {"k": "x"}, "empty": {}}

	tt := newTestTerm(t)
	mf := NewMultiForm().AddPage(page()).AddPage(NewPage("empty"))
	if got, err := tt.multiForm(mf, "x", pageDown, "\r"); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("empty last page: got %v, %v; want %v", got, err, want)
	}

	mf = NewMultiForm().AddPage(NewPage("empty")).AddPage(page())
	if got, err := tt.multiForm(mf, "\r", "x", "\r"); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("empty first page: got %v, %v; want %v", got, err, want)
	}

	mf = NewMultiForm().AddPage(NewPage("empty"))
	if _, err := tt.multiForm(mf, "\x03"); !errors.Is(err, ErrInterrupt) {
		t.Errorf("Ctrl-C on empty page: got %v", err)
	}
}

// The status timer interrupts the wait for a key; that key must not be lost.
func TestStatusAutoClearKeepsKeys(t *testing.T) {
	t.Parallel()
	tt := newTestTerm(t)
	f := oneField("k")
	f.SetStatus("hello", 1)
	time.AfterFunc(1300*time.Millisecond, func() { tt.keyboard.WriteString("b\r") })
	got, err := tt.form(f, "a")
	if err != nil || got["k"] != "ab" {
		t.Fatalf("got %v, %v; want ab", got, err)
	}
	if f.statusMsg != "" {
		t.Errorf("status not cleared: %q", f.statusMsg)
	}
}
