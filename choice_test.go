package ginput

import (
	"bufio"
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// TestSelectKeys checks the row, the cursor and the value after every key.
func TestSelectKeys(t *testing.T) {
	const left, right, home, end = "\x1b[D", "\x1b[C", "\x1b[H", "\x1b[F"
	type step struct{ key, row, value string }
	colors := NewSelect("Red", "Green").WithOption("b", "Blue").WithOption("br", "Brown").WithPrompt("Color: ")
	for name, c := range map[string]struct {
		s     *SelectInput
		col   int
		steps []step
	}{
		"list": {colors, 9, []step{
			{"", "Color: < Red   > 1/4", "Red"},
			{right, "Color: < Green > 2/4", "Green"},
			{" ", "Color: < Blue  > 3/4", "b"},
			{left, "Color: < Green > 2/4", "Green"},
			{end, "Color: < Brown > 4/4", "br"},
			{right, "Color: < Red   > 1/4", "Red"}, // wraps
			{left, "Color: < Brown > 4/4", "br"},
			{home, "Color: < Red   > 1/4", "Red"},
			{"b", "Color: < Blue  > 3/4", "b"},
			{"B", "Color: < Brown > 4/4", "br"},
			{"b", "Color: < Blue  > 3/4", "b"},
			{"x", "Color: < Blue  > 3/4", "b"},
			{"\x7f", "Color: < Blue  > 3/4", "b"},
			{"\x1bb", "Color: < Blue  > 3/4", "b"}, // Alt-b is not b
		}},
		"wide labels": {NewSelect("中文", "a", "Ñandú").WithPrompt("語: ").WithDefault("a"), 6, []step{
			{"", "語: < a     > 2/3", "a"},
			{"ñ", "語: < Ñandú > 3/3", "Ñandú"},
			{"中", "語: < 中文  > 1/3", "中文"},
		}},
		"default not in the list": {NewSelect("a", "b").WithDefault("z"), 2, []step{
			{"", "< a >", "a"},
		}},
		"no options": {NewSelect(), 2, []step{
			{"", "<  >", ""}, {right, "<  >", ""}, {end, "<  >", ""}, {"a", "<  >", ""},
		}},
		"yes/no": {NewBool().WithPrompt("OK? ").sel, 6, []step{
			{"", "OK? < No  >", "false"},
			{"y", "OK? < Yes >", "true"},
			{"y", "OK? < Yes >", "true"},
			{"n", "OK? < No  >", "false"},
			{" ", "OK? < Yes >", "true"},
			{right, "OK? < No  >", "false"},
		}},
		"translated yes/no": {NewBool().WithLabels("Sí", "No").WithDefault(true).sel, 2, []step{
			{"", "< Sí >", "true"}, {"n", "< No >", "false"}, {"s", "< Sí >", "true"},
		}},
	} {
		f := &selectField{s: c.s}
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
			if got := rowText(screen.rows[0]); got != s.row || f.fieldValue() != s.value || screen.col != c.col {
				t.Errorf("%s, step %d (%q): %q = %q, cursor %d; want %q = %q, cursor %d",
					name, i, s.key, got, f.fieldValue(), screen.col, s.row, s.value, c.col)
			}
			if got := len(screen.rows[0]); got > f.drawnWidth() {
				t.Errorf("%s, step %d: %d columns drawn, drawnWidth = %d", name, i, got, f.drawnWidth())
			}
		}
	}
}

func TestSelectSetValue(t *testing.T) {
	f := NewForm().
		AddSelect("s", NewSelect("a", "b")).
		AddBool("b", NewBool())
	for _, c := range []struct{ key, set, want string }{
		{"s", "b", "b"},
		{"s", "nope", "b"}, // ignored
		{"b", "true", "true"},
		{"b", "0", "false"},
		{"b", "T", "true"},
		{"b", "maybe", "true"}, // ignored
	} {
		f.SetValue(c.key, c.set)
		if got := f.GetValue(c.key); got != c.want {
			t.Errorf("SetValue(%q, %q): got %q, want %q", c.key, c.set, got, c.want)
		}
	}
}

func TestChoiceFieldsFromJSON(t *testing.T) {
	var def FormDef
	err := json.Unmarshal([]byte(`{"labelColor": "green", "fields": [
		{"key": "size", "type": "select", "prompt": "Size: ", "default": "m", "offsetX": 3,
		 "options": [{"value": "s", "label": "Small"}, {"value": "m", "label": "Medium"}, {"value": "xl"}, "other", {"value": "", "label": ""}]},
		{"key": "news", "type": "bool", "default": "true", "noLabel": "Never", "inputColor": "red"},
		{"key": "terms", "type": "bool"}
	]}`), &def)
	if err != nil {
		t.Fatal(err)
	}
	def.ApplyDefaults(map[string]string{"terms": "true"}) // as saved by SaveValues
	f, err := NewFormFromDef(def)
	if err != nil {
		t.Fatal(err)
	}
	f.beginRead()
	size := f.entries[0].field.(*selectField).s
	want := []Option{{"s", "Small"}, {"m", "Medium"}, {"xl", "xl"}, {"other", "other"}, {"", ""}}
	if len(size.options) != len(want) {
		t.Fatalf("options: %v", size.options)
	}
	for i := range want {
		if size.options[i] != want[i] {
			t.Errorf("option %d: got %v, want %v", i, size.options[i], want[i])
		}
	}
	if size.promptColor != ColorGreen || f.entries[0].offsetX != 3 {
		t.Errorf("size: color %q, offset %d", size.promptColor, f.entries[0].offsetX)
	}
	news := f.entries[1].field.(*selectField).s
	if news.label(0) != "Yes" || news.label(1) != "Never" || news.inputColor != ColorRed {
		t.Errorf("news: %+v", news)
	}
	for key, want := range map[string]string{"size": "m", "news": "true", "terms": "true"} {
		if got := f.GetValue(key); got != want {
			t.Errorf("%s: got %q, want %q", key, got, want)
		}
	}

	for name, bad := range map[string]string{
		"options are required": `{"fields": [{"key": "a", "type": "select"}]}`,
		"key is required":      `{"fields": [{"type": "bool"}]}`,
		"parse form JSON":      `{"fields": [{"key": "a", "type": "select", "options": [3]}]}`,
	} {
		if _, err := NewFormFromJSON([]byte(bad)); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}
