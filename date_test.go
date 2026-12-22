package ginput

import (
	"bufio"
	"bytes"
	"strings"
	"testing"
	"time"
)

func day(iso string) time.Time {
	t, err := time.Parse(isoDate, iso)
	if err != nil {
		panic(err)
	}
	return t
}

// TestDateKeys checks the row, the cursor and the value after every key.
func TestDateKeys(t *testing.T) {
	const left, right, home, end, del, back, clear = "\x1b[D", "\x1b[C", "\x1b[H", "\x1b[F", "\x1b[3~", "\x7f", "\x15"
	type step struct {
		key, row string
		col      int
		value    string
	}
	for name, c := range map[string]struct {
		d     *DateInput
		steps []step
	}{
		"typing": {NewDate("DD/MM/YYYY").WithPrompt("D: "), []step{
			{"", "D: DD/MM/YYYY", 3, ""},
			{"x", "D: DD/MM/YYYY", 3, ""},
			{"/", "D: DD/MM/YYYY", 3, ""},
			{"3", "D: 3D/MM/YYYY", 4, ""},
			{"/", "D: 03/MM/YYYY", 6, ""},
			{"/", "D: 03/MM/YYYY", 6, ""}, // already there
			{"1", "D: 03/1M/YYYY", 7, ""},
			{"2", "D: 03/12/YYYY", 9, ""},
			{"/", "D: 03/12/YYYY", 9, ""}, // typed after the last digit
			{"2", "D: 03/12/2YYY", 10, ""},
			{"/", "D: 03/12/2YYY", 10, ""},
			{"0", "D: 03/12/20YY", 11, ""},
			{"2", "D: 03/12/202Y", 12, ""},
			{"6", "D: 03/12/2026", 13, "2026-12-03"},
			{"7", "D: 03/12/2026", 13, "2026-12-03"}, // full
			{right, "D: 03/12/2026", 13, "2026-12-03"},
			{back, "D: 03/12/202Y", 12, ""},
			{"8", "D: 03/12/2028", 13, "2028-12-03"},
			{clear, "D: DD/MM/YYYY", 3, ""},
			{back, "D: DD/MM/YYYY", 3, ""},
		}},
		"editing": {NewDate("DD/MM/YYYY").WithDefault(day("2026-12-31")).WithBrackets(), []step{
			{"", "[31/12/2026]", 1, "2026-12-31"},
			{"5", "[5D/12/2026]", 2, ""}, // a new day, not 51
			{".", "[05/12/2026]", 4, "2026-12-05"},
			{right, "[05/12/2026]", 5, "2026-12-05"},
			{"1", "[05/11/2026]", 7, "2026-11-05"}, // only the second digit
			{left, "[05/11/2026]", 5, "2026-11-05"},
			{del, "[05/1M/2026]", 5, ""},
			{"3", "[05/13/2026]", 7, ""}, // does not exist
			{end, "[05/13/2026]", 11, ""},
			{del, "[05/13/2026]", 11, ""},
			{left, "[05/13/2026]", 10, ""},
			{home, "[05/13/2026]", 1, ""},
			{left, "[05/13/2026]", 1, ""},
		}},
		"year first": {NewDate("YYYY-MM-DD").WithPlaceholder('_').WithPlaceholder('中'), []step{
			{"", "____-__-__", 0, ""},
			{"2", "2___-__-__", 1, ""}, {"0", "20__-__-__", 2, ""}, {"2", "202_-__-__", 3, ""}, {"8", "2028-__-__", 5, ""},
			{"-", "2028-__-__", 5, ""},
			{"2", "2028-2_-__", 6, ""}, {"-", "2028-02-__", 8, ""},
			{"2", "2028-02-2_", 9, ""}, {"9", "2028-02-29", 10, "2028-02-29"},
		}},
		"text and wide characters": {NewDate("DD日 MM de YYYY.").WithDefault(day("2026-01-02")), []step{
			{"", "02日 01 de 2026.", 0, "2026-01-02"},
			{"3", "3D日 01 de 2026.", 1, ""},
			{" ", "03日 01 de 2026.", 5, "2026-01-03"},
			{end, "03日 01 de 2026.", 16, "2026-01-03"},
		}},
	} {
		f := &dateField{d: c.d}
		f.fieldInit()
		var out bytes.Buffer
		w := bufio.NewWriter(&out)
		screen := newVT(1)
		f.fieldRender(w)
		for i, s := range c.steps {
			if s.key != "" {
				if r := f.fieldKey([]byte(s.key), w); r != keyNone {
					t.Errorf("%s, step %d (%q): result %v", name, i, s.key, r)
				}
			}
			w.Flush()
			screen.write(t, out.String())
			out.Reset()
			if got := rowText(screen.rows[0]); got != s.row || f.fieldValue() != s.value || screen.col != s.col {
				t.Errorf("%s, step %d (%q): %q = %q, cursor %d; want %q = %q, cursor %d",
					name, i, s.key, got, f.fieldValue(), screen.col, s.row, s.value, s.col)
			}
			if got := len(screen.rows[0]); got != f.drawnWidth() {
				t.Errorf("%s, step %d: %d columns drawn, drawnWidth = %d", name, i, got, f.drawnWidth())
			}
		}
	}
}

// Leaving the field completes the day and month, and leaves the cursor ready.
func TestDateLeave(t *testing.T) {
	w := bufio.NewWriter(&bytes.Buffer{})
	for _, c := range []struct {
		format, keys, value string
		cursor              int
	}{
		{"YYYY-MM-DD", "2026-1-5", "2026-01-05", 0},
		{"YYYY-MM-DD", "2026-1", "", 6},
		{"DD/MM/YYYY", "1/2/26", "", 6},
		{"DD/MM/YYYY", "0", "", 2},
		{"DD/MM/YYYY", "", "", 0},
	} {
		for key, want := range map[string]keyResult{"\r": keyConfirm, "\t": keyNext, "\x1b[Z": keyPrev, "\x1b[A": keyUp, "\x1b[B": keyDown} {
			f := &dateField{d: NewDate(c.format)}
			for _, k := range c.keys {
				f.fieldKey([]byte(string(k)), w)
			}
			if got := f.fieldKey([]byte(key), w); got != want || f.fieldValue() != c.value || f.value.cursor != c.cursor {
				t.Errorf("%q + %q: result %v, value %q, cursor %d; want %v, %q, %d",
					c.keys, key, got, f.fieldValue(), f.value.cursor, want, c.value, c.cursor)
			}
		}
	}
}

func TestDateCheck(t *testing.T) {
	limits := func() *DateInput {
		return NewDate("DD/MM/YYYY").WithMin(day("2026-02-01")).WithMax(day("2026-02-28"))
	}
	w := bufio.NewWriter(&bytes.Buffer{})
	for _, c := range []struct {
		d          *DateInput
		keys, want string
	}{
		{limits(), "", ""}, // optional
		{limits(), "01022026", ""},
		{limits(), "28022026", ""},
		{limits(), "31012026", "The date must be 01/02/2026 or later"},
		{limits(), "01032026", "The date must be 28/02/2026 or earlier"},
		{limits(), "29022026", "Invalid date (DD/MM/YYYY)"},
		{limits(), "0102", "Invalid date (DD/MM/YYYY)"},
		{limits().WithMessage("Data incorrecta"), "01032026", "Data incorrecta"},
		{limits().WithMessage("Data incorrecta"), "01022026", ""},
		{limits().WithMin(time.Time{}), "31011999", ""},
		{NewDate("YYYY-MM-DD"), "2026-1-5", ""}, // completed by the check
	} {
		f := &dateField{d: c.d}
		for _, k := range c.keys {
			f.fieldKey([]byte(string(k)), w)
		}
		if got := f.fieldCheck(englishMessages); got != c.want {
			t.Errorf("%q: got %q, want %q", c.keys, got, c.want)
		}
	}
}

func TestDateSetValue(t *testing.T) {
	f := NewForm().AddDate("d", NewDate("DD/MM/YYYY"))
	for _, c := range []struct{ set, want string }{
		{"2026-12-03", "2026-12-03"},
		{"03/12/2025", "2026-12-03"}, // ignored
		{"2026-02-30", "2026-12-03"}, // ignored
		{"2024-02-29", "2024-02-29"},
		{"", ""},
	} {
		f.SetValue("d", c.set)
		if got := f.GetValue("d"); got != c.want {
			t.Errorf("SetValue(%q): got %q, want %q", c.set, got, c.want)
		}
	}
}

func TestInvalidDateFormatPanics(t *testing.T) {
	for _, format := range []string{"", "DD/MM", "DD/MM/YY", "DD/MM/YYYY/DD", "D/MM/YYYY", "DDD/MM/YYYY", "DD\nMM\nYYYY", "dd/mm/yyyy"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("NewDate(%q) did not panic", format)
				}
			}()
			NewDate(format)
		}()
	}
}

func TestDateFromJSON(t *testing.T) {
	def := FormDef{LabelColor: "green", Fields: []FieldDef{
		{Key: "iso", Type: "date", Default: "2026-05-06", Required: true},
		{Key: "eu", Type: "date", Format: "DD/MM/YYYY", Prompt: "Dia: ", Min: "2026-01-01", Max: "2026-12-31",
			Message: "Data incorrecta", Brackets: true, Placeholder: "_", InputColor: "red", OffsetX: 2},
		{Key: "now", Type: "date", Default: "today", Min: "today"},
		{Key: "bad", Type: "date", Default: "06/05/2026"}, // ignored
	}}
	def.ApplyDefaults(map[string]string{"eu": "2027-01-01"}) // as saved by SaveValues
	before := time.Now().Format(isoDate)
	f, err := NewFormFromDef(def)
	after := time.Now().Format(isoDate)
	if err != nil {
		t.Fatal(err)
	}
	f.beginRead()
	for key, want := range map[string]string{"iso": "2026-05-06", "eu": "2027-01-01", "bad": ""} {
		if got := f.GetValue(key); got != want {
			t.Errorf("%s: got %q, want %q", key, got, want)
		}
	}
	if got := f.GetValue("now"); got != before && got != after {
		t.Errorf("today: got %q, want %q", got, after)
	}
	eu := f.entries[1].field.(*dateField).d
	if eu.promptColor != ColorGreen || eu.inputColor != ColorRed || !eu.brackets || eu.placeholder != '_' || eu.prompt != "Dia: " || f.entries[1].offsetX != 2 {
		t.Errorf("options: %+v", eu)
	}
	if got := f.checkRules(); got == nil || got.Field != "eu" || got.Message != "Data incorrecta" {
		t.Errorf("limits: got %v", got)
	}
	f.SetValue("eu", "2026-01-01")
	if got := f.checkRules(); got != nil {
		t.Errorf("valid dates: got %v", got)
	}
	f.SetValue("iso", "")
	if got := f.checkRules(); got == nil || got.Message != "This field is required" {
		t.Errorf("required: got %v", got)
	}

	for want, field := range map[string]string{
		"invalid date format":            `"type": "date", "format": "DD/MM/YY"`,
		`min: invalid date "01/01/2026"`: `"type": "date", "min": "01/01/2026"`,
		"max: invalid date":              `"type": "date", "max": "2026-02-30"`,
		"min is later than max":          `"type": "date", "min": "2026-02-02", "max": "2026-02-01"`,
		"single character":               `"type": "date", "placeholder": "__"`,
		"minLen and pattern are only":    `"type": "date", "pattern": "x"`,
		"min and max are only":           `"maxLen": 3, "min": "today"`,
		"format is only":                 `"type": "bool", "format": "date"`,
	} {
		if _, err := NewFormFromJSON([]byte(`{"fields": [{"key": "a", ` + field + `}]}`)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", field, err, want)
		}
	}
}
