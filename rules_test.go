package ginput

import (
	"errors"
	"strings"
	"testing"
)

func TestRules(t *testing.T) {
	const required, format = "This field is required", "Invalid format"
	noAdmin := Check(func(v string) error {
		if v == "admin" || v == "" {
			return errors.New("Not allowed")
		}
		return nil
	})
	text := func(v string) formField { return &textField{inp: New(50), buf: []rune(v)} }
	number := func(v string) formField {
		f := &numericField{n: NewNumeric(5, 2).WithNegative()}
		f.fieldSetValue(v)
		return f
	}
	choice := func(v string) formField {
		f := &selectField{s: NewSelect("", "a")}
		f.fieldSetValue(v)
		return f
	}
	yesNo := func(v string) formField {
		f := &selectField{s: NewBool().sel}
		f.fieldSetValue(v)
		return f
	}
	for _, c := range []struct {
		name  string
		rule  Rule
		field formField
		want  string // message; empty = accepted
	}{
		{"required text", Required(), text(""), required},
		{"required text, spaces", Required(), text("  "), required},
		{"required text", Required(), text("a"), ""},
		{"required number", Required(), number("0"), required},
		{"required number", Required(), number("-0.01"), ""},
		{"required option", Required(), choice(""), required},
		{"required option", Required(), choice("a"), ""},
		{"required yes", Required(), yesNo("false"), required},
		{"required yes", Required(), yesNo("true"), ""},
		{"own message", Required().Message("Cal el nom"), text(""), "Cal el nom"},
		{"min length", MinLen(3), text("ab"), "At least 3 characters are required"},
		{"min length, characters", MinLen(3), text("àéî"), ""},
		{"min length, optional", MinLen(3), text(""), ""},
		{"pattern", Pattern(`\d{5}`), text("17001"), ""},
		{"pattern, whole value", Pattern(`\d{5}`), text("170012"), format},
		{"pattern, alternatives", Pattern(`a|b`), text("ax"), format},
		{"pattern, optional", Pattern(`\d{5}`), text(""), ""},
		{"pattern, own message", Pattern(`\d`).Message("One digit"), text("x"), "One digit"},
		{"email", Email(), text("a.b+c@example.co.uk"), ""},
		{"email, no domain", Email(), text("a@"), "Invalid e-mail address"},
		{"email, no dot", Email(), text("a@b"), "Invalid e-mail address"},
		{"email, dots", Email(), text("a@b..c"), "Invalid e-mail address"},
		{"email, spaces", Email(), text("a b@c.d"), "Invalid e-mail address"},
		{"email, two", Email(), text("a@b@c.d"), "Invalid e-mail address"},
		{"date", Date("DD/MM/YYYY"), text("29/02/2028"), ""},
		{"date that does not exist", Date("DD/MM/YYYY"), text("29/02/2027"), "Invalid date (DD/MM/YYYY)"},
		{"date in another format", Date("YYYY-MM-DD"), text("01/02/2027"), "Invalid date (YYYY-MM-DD)"},
		{"check", noAdmin, text("admin"), "Not allowed"},
		{"check, empty too", noAdmin, text(""), "Not allowed"},
		{"check", noAdmin, text("ana"), ""},
		{"check, own message", noAdmin.Message("No"), text("admin"), "No"},
		{"zero rule", Rule{}, text(""), ""},
	} {
		got, ok := c.rule.test(c.field, englishMessages)
		if got != c.want || ok != (c.want == "") {
			t.Errorf("%s, %q: got %q, %v; want %q", c.name, c.field.fieldValue(), got, ok, c.want)
		}
	}
}

func TestInvalidPatternPanics(t *testing.T) {
	for _, expr := range []string{"(", "a)(b"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Pattern(%q) did not panic", expr)
				}
			}()
			Pattern(expr)
		}()
	}
}

func TestRulesFromJSON(t *testing.T) {
	f, err := NewFormFromJSON([]byte(`{"fields": [
		{"key": "name",  "maxLen": 20, "required": true, "minLen": 3},
		{"type": "separator"},
		{"key": "mail",  "maxLen": 20, "format": "email", "message": "Correu incorrecte"},
		{"key": "day",   "maxLen": 10, "format": "date"},
		{"key": "birth", "maxLen": 10, "format": "date:DD/MM/YYYY"},
		{"key": "zip",   "maxLen": 5,  "pattern": "\\d{5}"},
		{"key": "qty",   "type": "numeric", "maxIntegers": 3, "required": true},
		{"key": "terms", "type": "bool", "required": true, "message": "Cal acceptar"},
		{"key": "free",  "maxLen": 5}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	f.beginRead()
	// Each step fixes the field reported by the previous one.
	for _, c := range []struct{ set, value, field, message string }{
		{"", "", "name", "This field is required"},
		{"name", "Al", "name", "At least 3 characters are required"},
		{"name", "Ana", "qty", "This field is required"},
		{"mail", "x", "mail", "Correu incorrecte"},
		{"mail", "a@b.cat", "qty", "This field is required"},
		{"day", "2027-13-01", "day", "Invalid date (YYYY-MM-DD)"},
		{"day", "2027-12-01", "qty", "This field is required"},
		{"birth", "2027-12-01", "birth", "Invalid date (DD/MM/YYYY)"},
		{"birth", "01/12/2027", "qty", "This field is required"},
		{"zip", "1700", "zip", "Invalid format"},
		{"zip", "17001", "qty", "This field is required"},
		{"qty", "3", "terms", "Cal acceptar"},
		{"terms", "true", "", ""},
	} {
		f.SetValue(c.set, c.value)
		var got ValidationError
		if invalid := f.checkRules(); invalid != nil {
			got = *invalid
		}
		if got.Field != c.field || got.Message != c.message {
			t.Errorf("after %s = %q: got %q %q, want %q %q", c.set, c.value, got.Field, got.Message, c.field, c.message)
		}
	}

	for want, field := range map[string]string{
		"greater than maxLen":  `"maxLen": 3, "minLen": 4`,
		"pattern: error":       `"maxLen": 3, "pattern": "("`,
		`unknown format "url"`: `"maxLen": 3, "format": "url"`,
		`"date:DD/MM"`:         `"maxLen": 3, "format": "date:DD/MM"`,
		"only for text fields": `"type": "numeric", "maxIntegers": 3, "minLen": 2`,
	} {
		if _, err := NewFormFromJSON([]byte(`{"fields": [{"key": "a", ` + field + `}]}`)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", field, err, want)
		}
	}
}
