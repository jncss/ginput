package ginput

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

const catalan = `{
	"required": "Aquest camp és obligatori",
	"minLen": "Calen almenys {min} caràcters",
	"pattern": "Format incorrecte",
	"email": "Adreça electrònica incorrecta",
	"date": "Data incorrecta ({format})",
	"dateMin": "La data ha de ser {date} o posterior",
	"dateMax": "La data ha de ser {date} o anterior",
	"yes": "Sí",
	"no": "No"
}`

// All messages must have an English text, a JSON key, and a place in complete
// and in the README.
func TestMessagesComplete(t *testing.T) {
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	english := reflect.ValueOf(englishMessages)
	completed := reflect.ValueOf(Messages{}.complete())
	for i := 0; i < english.NumField(); i++ {
		field := english.Type().Field(i)
		text := english.Field(i).String()
		if text == "" || completed.Field(i).String() != text {
			t.Errorf("%s: English %q, completed %q", field.Name, text, completed.Field(i))
		}
		key := strings.TrimSuffix(field.Tag.Get("json"), ",omitempty")
		if row := "| `" + field.Name + "` | `" + key + "` | " + text + " |"; !strings.Contains(string(readme), row) {
			t.Errorf("not in the README: %s", row)
		}
		var m Messages // a text of its own is kept
		reflect.ValueOf(&m).Elem().Field(i).SetString("x")
		if got := reflect.ValueOf(m.complete()).Field(i).String(); got != "x" {
			t.Errorf("%s: got %q, want x", field.Name, got)
		}
	}
}

func TestTranslatedMessages(t *testing.T) {
	fields := `[
		{"key": "req",   "maxLen": 9, "required": true},
		{"key": "min",   "maxLen": 9, "minLen": 4, "default": "a"},
		{"key": "pat",   "maxLen": 9, "pattern": "b", "default": "a"},
		{"key": "mail",  "maxLen": 9, "format": "email", "default": "a"},
		{"key": "text",  "maxLen": 9, "format": "date:DD/MM/YYYY", "default": "a"},
		{"key": "early", "type": "date", "format": "DD/MM/YYYY", "min": "2026-02-01", "default": "2026-01-01"},
		{"key": "late",  "type": "date", "max": "2026-02-01", "default": "2027-01-01"},
		{"key": "own",   "maxLen": 9, "required": true, "message": "Propi"}
	]`
	want := []string{
		"Aquest camp és obligatori", "Calen almenys 4 caràcters", "Format incorrecte", "Adreça electrònica incorrecta",
		"Data incorrecta (DD/MM/YYYY)", "La data ha de ser 01/02/2026 o posterior", "La data ha de ser 2026-02-01 o anterior", "Propi",
	}
	f, err := NewFormFromJSON([]byte(`{"messages": ` + catalan + `, "fields": ` + fields + `}`))
	if err != nil {
		t.Fatal(err)
	}
	mf, err := NewMultiFormFromJSON([]byte(`{"messages": ` + catalan + `, "pages": [{"key": "p", "fields": ` + fields + `}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		form  *Form
		check func() *ValidationError
	}{"Form": {f, f.checkRules}, "MultiForm": {mf.pages[0].form, mf.checkRules}} {
		c.form.beginRead()
		all := c.form.entries
		for i, e := range all {
			c.form.entries = []*formEntry{e} // only this one
			if got := c.check(); got == nil || got.Message != want[i] {
				t.Errorf("%s, %s: got %v, want %q", name, e.key, got, want[i])
			}
		}
		c.form.entries = all
	}

	// Only what is given changes. A Check rule has its own text.
	f = NewForm().WithMessages(Messages{Date: "Mala data"}).
		Add("a", New(5)).WithRules("a", Required()).
		Add("b", New(5)).WithRules("b", Check(func(string) error { return Invalid("", "Meu") }))
	if got := f.checkRules(); got == nil || got.Message != "This field is required" {
		t.Errorf("not translated: got %v", got)
	}
	f.SetValue("a", "x")
	if got := f.checkRules(); got == nil || !strings.Contains(got.Message, "Meu") {
		t.Errorf("Check: got %v", got)
	}
}

func TestTranslatedYesNo(t *testing.T) {
	var m Messages
	if err := json.Unmarshal([]byte(catalan), &m); err != nil {
		t.Fatal(err)
	}
	m.No = "Mai"
	f, err := NewFormFromJSON([]byte(`{"fields": [
		{"key": "a", "type": "bool"},
		{"key": "b", "type": "bool", "noLabel": "Gens"},
		{"key": "c", "type": "select", "options": ["Yes", "No"]}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	f.AddBool("d", NewBool().WithLabels("Yes", "No")) // chosen for this field
	for _, c := range []struct {
		m    Messages
		want []string
	}{
		{m, []string{"Sí Mai", "Sí Gens", "Yes No", "Yes No"}},
		{Messages{}, []string{"Yes No", "Yes Gens", "Yes No", "Yes No"}}, // back to English
	} {
		f.WithMessages(c.m).translateFields(f.messages)
		for i, e := range f.entries {
			s := e.field.(*selectField).s
			if got := s.label(0) + " " + s.label(1); got != c.want[i] {
				t.Errorf("%s: got %q, want %q", e.key, got, c.want[i])
			}
		}
	}
	var out bytes.Buffer
	w := bufio.NewWriter(&out)
	f.entries[0].field.fieldRender(w)
	w.Flush()
	checkScreen(t, out.String(), 1, "< Yes >")
}
