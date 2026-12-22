// Package ginput – cancelling a form with Esc.
package ginput

import "time"

// WithEscCancel makes the Esc key cancel the form like Ctrl-C: Read returns
// ErrInterrupt. By default Esc does nothing. While a list is open, Esc only
// closes the list.
// Returns the same *Form so calls can be chained.
func (f *Form) WithEscCancel() *Form {
	f.escCancel = true
	return f
}

// WithEscConfirm is like WithEscCancel, but if the user has changed any field,
// Esc shows a question in the status line (see Messages.Discard) and has to be
// pressed again to cancel the form. Any other key goes on editing.
//
// What SetValue writes from a callback in a field that the user has not touched
// is not a change. Ctrl-C always cancels at once.
// Returns the same *Form so calls can be chained.
func (f *Form) WithEscConfirm() *Form {
	f.escConfirm = true
	return f.WithEscCancel()
}

// WithEscCancel makes the Esc key cancel the form like Ctrl-C, from any page. See
// Form.WithEscCancel; that of the forms of the pages is ignored.
// Returns the same *MultiForm for chaining.
func (mf *MultiForm) WithEscCancel() *MultiForm {
	mf.escCancel = true
	return mf
}

// WithEscConfirm is like WithEscCancel, but Esc has to be pressed twice if the
// user has changed a field of any page. See Form.WithEscConfirm.
// Returns the same *MultiForm for chaining.
func (mf *MultiForm) WithEscConfirm() *MultiForm {
	mf.escConfirm = true
	return mf.WithEscCancel()
}

// fieldState is what is compared to know whether a field has been edited. The
// value is not enough: that of an incomplete date is empty.
type fieldState struct {
	value string
	empty bool
}

func (e *formEntry) state() fieldState {
	return fieldState{e.field.fieldValue(), e.field.fieldEmpty()}
}

func (e *formEntry) edited() bool { return e.interactive && e.state() != e.start }

// markStart takes the current values as those without changes.
func (f *Form) markStart() {
	for _, e := range f.entries {
		e.start = e.state()
	}
}

// edited reports whether the user has changed any field.
func (f *Form) edited() bool {
	for _, e := range f.entries {
		if e.edited() {
			return true
		}
	}
	return false
}

func (mf *MultiForm) edited() bool {
	for _, p := range mf.pages {
		if p.form.edited() {
			return true
		}
	}
	return false
}

// statusState is the content of the status line while the question is shown.
type statusState struct {
	msg     string
	clearAt time.Time
	invalid bool
}

// askDiscard shows the question of WithEscConfirm in the status line.
func (f *Form) askDiscard() {
	f.hidden = &statusState{f.statusMsg, f.statusClearAt, f.statusInvalid}
	f.SetStatus(f.messages.complete().Discard, 0)
}

// restoreStatus puts back what the question has replaced.
func (f *Form) restoreStatus() {
	f.statusMsg, f.statusClearAt, f.statusInvalid = f.hidden.msg, f.hidden.clearAt, f.hidden.invalid
	f.hidden = nil
}

func (mf *MultiForm) askDiscard() {
	mf.hidden = &statusState{mf.statusMsg, mf.statusClearAt, mf.statusInvalid}
	mf.SetStatus(mf.messages.complete().Discard, 0)
}

func (mf *MultiForm) restoreStatus() {
	mf.statusMsg, mf.statusClearAt, mf.statusInvalid = mf.hidden.msg, mf.hidden.clearAt, mf.hidden.invalid
	mf.hidden = nil
}
