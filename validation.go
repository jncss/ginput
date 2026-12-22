// Package ginput – ValidationError: reject a submit and keep the form open.
package ginput

// ValidationError rejects a submit without closing the form. When an OnSubmit
// callback returns one (also wrapped with %w), Read does not return: all values
// are kept, Message is shown in the status line until the next submit, and the
// cursor moves to Field so that the user can correct it.
//
// Use Invalid or InvalidPage to create one.
type ValidationError struct {
	Page    string // MultiForm only; empty = look for Field on every page
	Field   string // field to focus; empty or unknown = keep the current one
	Message string // status line text; empty = leave the status line alone
}

func (e *ValidationError) Error() string {
	if e.Message == "" {
		return "invalid value"
	}
	return e.Message
}

// Invalid returns a ValidationError for the named field. In a MultiForm the
// field is looked up on the current page first, then on the others.
//
//	form.OnSubmit(func(v map[string]string) error {
//		if v["name"] == "" {
//			return ginput.Invalid("name", "Name is required")
//		}
//		return nil
//	})
func Invalid(field, message string) error {
	return &ValidationError{Field: field, Message: message}
}

// InvalidPage is like Invalid for a field on a specific page of a MultiForm.
// If field is empty, the first field of the page is focused.
func InvalidPage(page, field, message string) error {
	return &ValidationError{Page: page, Field: field, Message: message}
}
