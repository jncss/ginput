// Package ginput – Rule: conditions that a field must meet to submit a form.
package ginput

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Rule is a condition on the value of a form field, added with WithRules. Rules
// are checked when the form is submitted, before OnSubmit. If one is not met,
// the form stays open, shows its message in the status line, and moves the
// cursor to the field, as with Invalid.
//
// Unlike the validators of WithValidator, which accept or reject each character
// while typing, rules apply to the whole value.
//
// All rules except Required and Check accept an empty value, so that a field can
// be optional and still have a format.
type Rule struct {
	required bool
	check    func(value string) error
	text     func(Messages) string // the message to show; nil = that of the error of check
	message  string                // replaces the message of the rule if not empty
}

// Message returns a copy of the rule that shows text when it is not met. To
// translate the messages of all rules of a form, see Form.WithMessages.
//
//	form.WithRules("name", ginput.Required().Message("Cal indicar un nom"))
func (r Rule) Message(text string) Rule {
	r.message = text
	return r
}

// Required rejects an empty field: a text field without text (or only spaces),
// a numeric field with zero, a date field without a date, a list with an option
// whose value is empty, a multiple selection without marks, or a yes/no field
// answered no.
func Required() Rule {
	return Rule{required: true, text: func(m Messages) string { return m.Required }}
}

// MinLen requires at least n characters.
func MinLen(n int) Rule {
	return optional(func(value string) bool {
		return utf8.RuneCountInString(value) >= n
	}, func(m Messages) string { return fillIn(m.MinLen, "min", strconv.Itoa(n)) })
}

// Pattern requires the whole value to match a regular expression. It panics if
// expr is not valid.
//
//	form.WithRules("zip", ginput.Pattern(`\d{5}`).Message("The ZIP code has 5 digits"))
func Pattern(expr string) Rule {
	r, err := patternRule(expr)
	if err != nil {
		panic("ginput: Pattern: " + err.Error())
	}
	return r
}

func patternRule(expr string) (Rule, error) {
	// Compile it alone first, so that something like "a)(b" is not accepted.
	if _, err := regexp.Compile(expr); err != nil {
		return Rule{}, err
	}
	re, err := regexp.Compile(`^(?:` + expr + `)$`)
	if err != nil {
		return Rule{}, err
	}
	return optional(re.MatchString, func(m Messages) string { return m.Pattern }), nil
}

var emailRegexp = regexp.MustCompile(`^[^\s@]+@[^\s@.]+(\.[^\s@.]+)+$`)

// Email requires something with the form of an e-mail address. It does not
// check that the address exists.
func Email() Rule {
	return optional(emailRegexp.MatchString, func(m Messages) string { return m.Email })
}

// Date requires a date that exists, written like format, where DD, MM and YYYY
// are the day, month and year: "DD/MM/YYYY", "YYYY-MM-DD"… It is for text fields;
// a DateInput already checks its date.
func Date(format string) Rule {
	layout := strings.NewReplacer("YYYY", "2006", "MM", "01", "DD", "02").Replace(format)
	return optional(func(value string) bool {
		_, err := time.Parse(layout, value)
		return err == nil
	}, func(m Messages) string { return fillIn(m.Date, "format", format) })
}

// Check uses fn as a rule. The text of the error is shown to the user. fn is
// also called with an empty value.
func Check(fn func(value string) error) Rule { return Rule{check: fn} }

var errRule = errors.New("rule not met")

// optional returns a rule that accepts an empty value, or one accepted by check.
func optional(check func(string) bool, text func(Messages) string) Rule {
	return Rule{text: text, check: func(value string) error {
		if value == "" || check(value) {
			return nil
		}
		return errRule
	}}
}

// test returns the message to show if the field does not meet the rule.
func (r Rule) test(field formField, m Messages) (message string, ok bool) {
	var err error
	switch {
	case r.required && field.fieldEmpty():
		err = errRule
	case r.check != nil:
		err = r.check(field.fieldValue())
	}
	switch {
	case err == nil:
		return "", true
	case r.message != "":
		return r.message, false
	case r.text != nil:
		return r.text(m), false
	}
	return err.Error(), false
}

// WithRules adds conditions that the named field must meet to submit the form.
// They are checked in order, and only the first one that fails is reported.
// key must match the key passed when the field was added.
// Returns the same *Form so calls can be chained.
func (f *Form) WithRules(key string, rules ...Rule) *Form {
	if i := f.fieldIndex(key); i >= 0 {
		f.entries[i].rules = append(f.entries[i].rules, rules...)
	}
	return f
}

// WithRules adds conditions that the named field must meet to submit the form.
// See Form.WithRules.
// Returns the same *Page for chaining.
func (p *Page) WithRules(key string, rules ...Rule) *Page {
	p.form.WithRules(key, rules...)
	return p
}

// checkRules returns an error for the first field that has an invalid value, such
// as a date that does not exist, or does not meet its rules, or nil.
func (f *Form) checkRules() *ValidationError { return f.checkRulesWith(f.messages) }

func (f *Form) checkRulesWith(m Messages) *ValidationError {
	m = m.complete()
	for _, e := range f.entries {
		if c, ok := e.field.(fieldChecker); ok {
			if message := c.fieldCheck(m); message != "" {
				return &ValidationError{Field: e.key, Message: message}
			}
		}
		for _, r := range e.rules {
			if message, ok := r.test(e.field, m); !ok {
				return &ValidationError{Field: e.key, Message: message}
			}
		}
	}
	return nil
}

// checkRules is like Form.checkRules for all pages, in order.
func (mf *MultiForm) checkRules() *ValidationError {
	for _, p := range mf.pages {
		if invalid := p.form.checkRulesWith(mf.messages); invalid != nil {
			invalid.Page = p.key
			return invalid
		}
	}
	return nil
}

// rules returns the rules of a JSON field definition.
func (fd *FieldDef) rules() ([]Rule, error) {
	var rules []Rule
	if fd.Required {
		rules = append(rules, Required())
	}
	isText, isDate := fd.Type == "" || fd.Type == "text", fd.Type == "date"
	if !isText && (fd.MinLen != 0 || fd.Pattern != "") {
		return nil, fmt.Errorf("ginput: field %q: minLen and pattern are only for text fields", fd.Key)
	}
	if !isText && !isDate && fd.Format != "" {
		return nil, fmt.Errorf("ginput: field %q: format is only for text and date fields", fd.Key)
	}
	if !isDate && (fd.Min != "" || fd.Max != "") {
		return nil, fmt.Errorf("ginput: field %q: min and max are only for date fields", fd.Key)
	}
	if isText && fd.MinLen > fd.MaxLen {
		return nil, fmt.Errorf("ginput: field %q: minLen is greater than maxLen", fd.Key)
	}
	if fd.MinLen > 0 {
		rules = append(rules, MinLen(fd.MinLen))
	}
	switch name, arg, _ := strings.Cut(fd.Format, ":"); {
	case fd.Format == "" || isDate: // of a date field: see newDateFromDef
	case fd.Format == "email":
		rules = append(rules, Email())
	case fd.Format == "date":
		rules = append(rules, Date("YYYY-MM-DD"))
	case name == "date" && strings.Contains(arg, "DD") && strings.Contains(arg, "MM") && strings.Contains(arg, "YYYY"):
		rules = append(rules, Date(arg))
	default:
		return nil, fmt.Errorf("ginput: field %q: unknown format %q (want \"email\", \"date\", or \"date:\" with DD, MM and YYYY)", fd.Key, fd.Format)
	}
	if fd.Pattern != "" {
		r, err := patternRule(fd.Pattern)
		if err != nil {
			return nil, fmt.Errorf("ginput: field %q: pattern: %w", fd.Key, err)
		}
		rules = append(rules, r)
	}
	if fd.Message != "" {
		for i := range rules {
			rules[i].message = fd.Message
		}
	}
	return rules, nil
}
