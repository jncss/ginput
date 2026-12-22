// Package ginput – Messages: the texts that the package shows by itself.
package ginput

import "strings"

// Messages are the texts that a form shows by itself, to translate them with
// WithMessages. Those left empty are shown in English. The text given to a rule
// or field, as with Rule.Message, is used instead of these.
//
// Some texts can contain a name in braces, which is replaced by its value.
type Messages struct {
	Required  string `json:"required,omitempty"`  // This field is required
	MinLen    string `json:"minLen,omitempty"`    // At least {min} characters are required
	Pattern   string `json:"pattern,omitempty"`   // Invalid format
	Email     string `json:"email,omitempty"`     // Invalid e-mail address
	Date      string `json:"date,omitempty"`      // Invalid date ({format})
	DateMin   string `json:"dateMin,omitempty"`   // The date must be {date} or later
	DateMax   string `json:"dateMax,omitempty"`   // The date must be {date} or earlier
	File      string `json:"file,omitempty"`      // The file does not exist
	Folder    string `json:"folder,omitempty"`    // The folder does not exist
	Extension string `json:"extension,omitempty"` // The name of the file must end in {extensions}
	Discard   string `json:"discard,omitempty"`   // There are changes: press Esc again to discard them
	Yes       string `json:"yes,omitempty"`       // Yes, in the yes/no fields
	No        string `json:"no,omitempty"`        // No
}

var englishMessages = Messages{
	Required:  "This field is required",
	MinLen:    "At least {min} characters are required",
	Pattern:   "Invalid format",
	Email:     "Invalid e-mail address",
	Date:      "Invalid date ({format})",
	DateMin:   "The date must be {date} or later",
	DateMax:   "The date must be {date} or earlier",
	File:      "The file does not exist",
	Folder:    "The folder does not exist",
	Extension: "The name of the file must end in {extensions}",
	Discard:   "There are changes: press Esc again to discard them",
	Yes:       "Yes",
	No:        "No",
}

// complete returns m with the empty texts in English.
func (m Messages) complete() Messages {
	en := englishMessages
	for _, t := range []struct{ text, english *string }{
		{&m.Required, &en.Required}, {&m.MinLen, &en.MinLen}, {&m.Pattern, &en.Pattern},
		{&m.Email, &en.Email}, {&m.Date, &en.Date}, {&m.DateMin, &en.DateMin},
		{&m.DateMax, &en.DateMax}, {&m.File, &en.File}, {&m.Folder, &en.Folder}, {&m.Extension, &en.Extension}, {&m.Discard, &en.Discard}, {&m.Yes, &en.Yes}, {&m.No, &en.No},
	} {
		if *t.text == "" {
			*t.text = *t.english
		}
	}
	return m
}

// fillIn replaces {name} by value in a message.
func fillIn(message, name, value string) string {
	return strings.ReplaceAll(message, "{"+name+"}", value)
}

// WithMessages sets the texts that the form shows by itself, for example to
// translate them.
//
//	form.WithMessages(ginput.Messages{Required: "Aquest camp és obligatori", Yes: "Sí"})
//
// Returns the same *Form so calls can be chained.
func (f *Form) WithMessages(m Messages) *Form {
	f.messages = m
	return f
}

// WithMessages sets the texts that the form shows by itself in all pages, for
// example to translate them. See Form.WithMessages.
// Returns the same *MultiForm for chaining.
func (mf *MultiForm) WithMessages(m Messages) *MultiForm {
	mf.messages = m
	return mf
}

// translateFields sets the texts that are part of the fields.
func (f *Form) translateFields(m Messages) {
	m = m.complete()
	for _, e := range f.entries {
		if s, ok := e.field.(*selectField); ok && s.s.yesNo != nil {
			s.s.yesNo.setLabels(m)
		}
	}
}

// setLabels sets the labels that were not given to the field.
func (b *BoolInput) setLabels(m Messages) {
	labels := [2]string{m.Yes, m.No}
	for i, own := range b.ownLabel {
		if !own {
			b.sel.options[i].Label = labels[i]
		}
	}
}
