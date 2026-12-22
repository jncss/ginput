package ginput

import (
	"bufio"
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestJoinAndSplitValues(t *testing.T) {
	for _, c := range []struct {
		values []string
		want   string
	}{
		{nil, ""},
		{[]string{"a"}, "a"},
		{[]string{"a", "b c", "ç"}, "a,b c,ç"},
		{[]string{"a,b", `c\`, `\,`, ","}, `a\,b,c\\,\\\,,\,`},
		{[]string{"a", ""}, "a,"},
	} {
		got := JoinValues(c.values...)
		if got != c.want {
			t.Errorf("JoinValues(%q): got %q, want %q", c.values, got, c.want)
		}
		if back := SplitValues(got); !reflect.DeepEqual(back, c.values) {
			t.Errorf("SplitValues(%q): got %q, want %q", got, back, c.values)
		}
	}
}

// TestMultiSelectKeys uses the list without a terminal, and checks its rows and
// the value.
func TestMultiSelectKeys(t *testing.T) {
	const down, ctrlA, back, clear = "\x1b[B", "\x01", "\x7f", "\x15"
	newField := func() *multiField {
		m := NewMultiSelect().WithOption("w", "Wifi").WithOption("b", "Breakfast").WithOption("p", "Parking").WithOption("a", "Àpats").
			WithPrompt("E: ").WithDefault("p", "unknown").WithWidth(9)
		f := &multiField{m: m}
		f.fieldInit()
		return f
	}
	for _, c := range []struct {
		keys, value string
		want        string // rows of the list, separated by |
	}{
		{"", "p", "E: <           > 3/4  [x] 1|     [ ] Wifi|     [ ] Breakfast|   > [x] Parking|     [ ] Àpats"},
		{" ", "", "E: <           > 3/4  [x] 0|     [ ] Wifi|     [ ] Breakfast|   > [ ] Parking|     [ ] Àpats"},
		{down + " ", "p,a", "E: <           > 4/4  [x] 2|     [ ] Wifi|     [ ] Breakfast|     [x] Parking|   > [x] Àpats"},
		{"wi ", "w,p", "E: < wi        > 1/1  [x] 2|   > [x] Wifi"}, // in the order of the list
		// After marking an option, text starts a new filter.
		{"wi br ", "w,b,p", "E: < br        > 1/1  [x] 3|   > [x] Breakfast"},
		{"wix" + back + " ", "w,p", "E: < wi        > 1/1  [x] 2|   > [x] Wifi"},
		{"a", "p", "E: < a         > 3/3  [x] 1|     [ ] Breakfast|     [x] Parking|   > [ ] Àpats"},
		{"a " + back, "p,a", "E: <           > 3/4  [x] 2|     [ ] Wifi|     [ ] Breakfast|   > [x] Parking|     [x] Àpats"},
		{"wi " + back + "f", "w,p", "E: < wf        > 0/0  [x] 2"}, // editing keeps the filter
		{"a" + ctrlA, "b,p,a", "E: < a         > 3/3  [x] 3|     [x] Breakfast|     [x] Parking|   > [x] Àpats"},
		{"a" + ctrlA + ctrlA, "", "E: < a         > 3/3  [x] 0|     [ ] Breakfast|     [ ] Parking|   > [ ] Àpats"},
		{ctrlA + clear, "w,b,p,a", "E: <           > 3/4  [x] 4|     [x] Wifi|     [x] Breakfast|   > [x] Parking|     [x] Àpats"},
		{"xyz ", "p", "E: < xyz       > 0/0  [x] 1"}, // nothing to mark
	} {
		f := newField()
		b := f.openBox()
		b.height = 4
		for keys := []byte(c.keys); len(keys) > 0; {
			n := keyLen(keys)
			if !f.boxKey(b, keys[:n]) {
				b.key(keys[:n])
			}
			keys = keys[n:]
		}
		if got := f.fieldValue(); got != "p" {
			t.Errorf("%q: value %q before accepting", c.keys, got)
		}
		var out bytes.Buffer
		w := bufio.NewWriter(&out)
		b.draw(w, 80)
		w.Flush()
		screen := newVT(5)
		screen.write(t, out.String())
		if got := strings.Join(nonBlank(screen.rows), "|"); got != c.want {
			t.Errorf("%q:\n%s\nwant:\n%s", c.keys, strings.ReplaceAll(got, "|", "\n"), strings.ReplaceAll(c.want, "|", "\n"))
		}
		// Enter accepts the marks even if nothing matches the filter.
		result, done := b.key([]byte("\r"))
		if result != keyConfirm || !done || !f.choose(b, result) || f.fieldValue() != c.value {
			t.Errorf("%q: Enter: %v, %v, value %q; want %q", c.keys, result, done, f.fieldValue(), c.value)
		}
	}
}

func TestMultiSelectField(t *testing.T) {
	options := func() *MultiSelectInput { return NewMultiSelect("Wifi", "Breakfast", "Parking").WithPrompt("E: ") }
	for name, c := range map[string]struct {
		m                 *MultiSelectInput
		value, row, clean string
	}{
		"none":       {options(), "", "E: <                          > 0/3 ▼", "E:"},
		"some":       {options(), "Parking,Wifi", "E: < Wifi, Parking            > 2/3 ▼", "E: Wifi, Parking"},
		"all":        {options(), "Wifi,Breakfast,Parking", "E: < Wifi, Breakfast, Parking > 3/3 ▼", "E: Wifi, Breakfast, Parking"},
		"narrow":     {options().WithWidth(8), "Wifi,Parking", "E: < Wifi, P… > 2/3 ▼", "E: Wifi, Parking"},
		"wide runes": {NewMultiSelect("中文", "日本").WithWidth(6), "中文,日本", "< 中文,… > 2/2 ▼", "中文, 日本"},
		"no options": {NewMultiSelect(), "", "<  > 0/0 ▼", ""},
	} {
		f := &multiField{m: c.m}
		f.fieldInit()
		f.fieldSetValue(c.value)
		for want, render := range map[string]func(*bufio.Writer){c.row: f.fieldRender, c.clean: f.fieldRenderClean} {
			var out bytes.Buffer
			w := bufio.NewWriter(&out)
			render(w)
			w.Flush()
			screen := newVT(1)
			screen.write(t, out.String())
			if got := rowText(screen.rows[0]); got != want {
				t.Errorf("%s: got %q, want %q", name, got, want)
			}
			if got := len(screen.rows[0]); want == c.row && got > f.drawnWidth() {
				t.Errorf("%s: %d columns drawn, drawnWidth = %d", name, got, f.drawnWidth())
			}
		}
	}
	w := bufio.NewWriter(&bytes.Buffer{})
	f := &multiField{m: options()}
	f.fieldInit()
	for _, c := range []struct {
		value, key string
		want       keyResult
	}{
		{"", " ", keyOpen}, {"", "w", keyOpen}, {"", "\r", keyConfirm}, {"", "\t", keyNext}, {"", "\x1b[Z", keyPrev}, {"", "\x1b[A", keyUp},
		{"", "\x1b[C", keyNone}, {"", "\x04", keyEOF}, {"Wifi", "\x04", keyNone}, {"Wifi", "\x03", keyInterrupt},
	} {
		f.fieldSetValue(c.value)
		if got := f.fieldKey([]byte(c.key), w); got != c.want {
			t.Errorf("%q with %q: got %v, want %v", c.key, c.value, got, c.want)
		}
	}
}

func TestMultiSelectFromJSON(t *testing.T) {
	var def FormDef
	if err := json.Unmarshal([]byte(`{"labelColor": "green", "fields": [
		{"key": "a", "type": "multiselect", "options": ["x", {"value": "y,z", "label": "Y"}, "w"], "default": "x", "listRows": 3, "width": 12,
		 "prompt": "A: ", "inputColor": "red", "offsetX": 2, "required": true, "message": "Tria"},
		{"key": "b", "type": "multiselect", "options": ["x", "y"], "default": "y,gone"}
	]}`), &def); err != nil {
		t.Fatal(err)
	}
	def.ApplyDefaults(map[string]string{"a": JoinValues("w", "y,z")}) // as saved by SaveValues
	f, err := NewFormFromDef(def)
	if err != nil {
		t.Fatal(err)
	}
	f.beginRead()
	if got, want := f.collect(), map[string]string{"a": `y\,z,w`, "b": "y"}; !reflect.DeepEqual(got, want) {
		t.Errorf("values: got %v, want %v", got, want)
	}
	m := f.entries[0].field.(*multiField).m
	if m.sel.listRows != 3 || m.width != 12 || m.sel.prompt != "A: " || m.sel.promptColor != ColorGreen || m.sel.inputColor != ColorRed || f.entries[0].offsetX != 2 {
		t.Errorf("options: %+v", m)
	}
	f.SetValue("a", "")
	if got := f.checkRules(); got == nil || got.Field != "a" || got.Message != "Tria" {
		t.Errorf("required: got %v", got)
	}
	for want, field := range map[string]string{
		"options are required": `"type": "multiselect"`,
		"need a value":         `"type": "multiselect", "options": [{"value": "", "label": "None"}]`,
	} {
		if _, err := NewFormFromJSON([]byte(`{"fields": [{"key": "a", ` + field + `}]}`)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", field, err, want)
		}
	}
}
