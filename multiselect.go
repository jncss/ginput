// Package ginput – MultiSelectInput: choose any number of options of a list.
package ginput

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"
)

// defaultMultiWidth is the maximum width of the field without WithWidth.
const defaultMultiWidth = 40

// MultiSelectInput lets the user mark any number of options of a list. The field
// takes a single row and shows the marked ones:
//
//	Extras: < Wifi, Parking         > 2/4 ▼
//
// Space or the start of a label open the list; without a form it is open from
// the start:
//
//	Extras: <                       > 2/4  [x] 2
//	          [x] Wifi
//	        > [ ] Breakfast
//	          [x] Parking
//	          [ ] Pool
//
// Keys in the list:
//   - Space         : mark or unmark the option
//   - Ctrl-A        : mark all the options shown, or unmark them if all are marked
//   - text          : filter, ignoring case and accents; after marking an
//     option, it starts a new filter
//   - Enter         : accept the marks and close the list
//   - Tab           : the same, and go to the next field (Shift-Tab: previous)
//   - Esc           : close the list and leave the marks as they were
//   - the others    : as in SelectInput.WithList
//
// In a Form the value is a string with the values of the marked options, in the
// order of the list and separated by commas. See SplitValues.
type MultiSelectInput struct {
	sel      *SelectInput // options, texts, colors, input and output
	defaults []string
	width    int // of the field; 0 = automatic
}

// NewMultiSelect creates a MultiSelectInput whose options have the same value
// and label. Use WithOption to add options that show a different text.
func NewMultiSelect(values ...string) *MultiSelectInput {
	return &MultiSelectInput{sel: NewSelect(values...).WithList(0)}
}

// WithOption appends an option that returns value, which must not be empty, and
// is shown as label.
// Returns the same *MultiSelectInput so calls can be chained.
func (m *MultiSelectInput) WithOption(value, label string) *MultiSelectInput {
	m.sel.WithOption(value, label)
	return m
}

// WithPrompt sets the text displayed before the field.
// Returns the same *MultiSelectInput so calls can be chained.
func (m *MultiSelectInput) WithPrompt(prompt string) *MultiSelectInput {
	m.sel.WithPrompt(prompt)
	return m
}

// WithDefault sets the values of the options marked at the start. Those that are
// not in the list are ignored.
// Returns the same *MultiSelectInput so calls can be chained.
func (m *MultiSelectInput) WithDefault(values ...string) *MultiSelectInput {
	m.defaults = values
	return m
}

// WithWidth sets the width of the field in columns. The labels that do not fit
// are not shown until the list is opened. By default it is what all of them
// need, up to 40.
// Returns the same *MultiSelectInput so calls can be chained.
func (m *MultiSelectInput) WithWidth(cols int) *MultiSelectInput {
	m.width = max(cols, 1)
	return m
}

// WithList sets how many options the list shows at a time (default 10). They are
// fewer if the terminal is too short.
// Returns the same *MultiSelectInput so calls can be chained.
func (m *MultiSelectInput) WithList(rows int) *MultiSelectInput {
	m.sel.WithList(rows)
	return m
}

// WithPromptColor sets the ANSI color used to render the prompt text.
// Returns the same *MultiSelectInput so calls can be chained.
func (m *MultiSelectInput) WithPromptColor(c Color) *MultiSelectInput {
	m.sel.WithPromptColor(c)
	return m
}

// WithInputColor sets the ANSI color used to render the field and the list.
// Returns the same *MultiSelectInput so calls can be chained.
func (m *MultiSelectInput) WithInputColor(c Color) *MultiSelectInput {
	m.sel.WithInputColor(c)
	return m
}

// WithInput sets the file used for reading keystrokes (default: os.Stdin).
// Must be a *os.File because terminal raw mode requires a file descriptor.
// Returns the same *MultiSelectInput so calls can be chained.
func (m *MultiSelectInput) WithInput(f *os.File) *MultiSelectInput {
	m.sel.WithInput(f)
	return m
}

// WithOutput sets the writer used for rendering (default: os.Stdout).
// Returns the same *MultiSelectInput so calls can be chained.
func (m *MultiSelectInput) WithOutput(w io.Writer) *MultiSelectInput {
	m.sel.WithOutput(w)
	return m
}

// Read puts the terminal into raw mode, lets the user mark options, and returns
// the values of the marked ones, in the order of the list.
//
// Errors:
//   - ErrInterrupt  when Ctrl-C is pressed.
//   - ErrEOF        when Ctrl-D is pressed with the list closed and no marks.
//   - ErrNotTerminal if the input is not a terminal.
//   - Any OS-level read error.
func (m *MultiSelectInput) Read() ([]string, error) {
	restore, err := rawMode(m.sel.in)
	if err != nil {
		return nil, err
	}
	defer restore()

	w := bufio.NewWriter(m.sel.out)
	f := &multiField{m: m}
	f.fieldInit()
	kr := newKeyReader(m.sel.in)
	defer kr.close()
	f.fieldRender(w)
	w.Flush()

	cols := kr.cols
	host := soloHost(w, kr, f, &cols, func() { f.fieldRender(w) })
	result, key := keyNone, []byte(nil)
	if len(m.sel.options) > 0 {
		result = keyOpen
	}
	for {
		if result == keyOpen {
			if result, err = openList(w, kr, f, key, host); err != nil {
				return nil, err
			}
			if result == keyNext || result == keyPrev { // there is no other field
				result = keyConfirm
			}
		}
		switch result {
		case keyConfirm:
			f.fieldRenderClean(w)
			fmt.Fprint(w, "\r\n")
			w.Flush()
			return f.values(), nil
		case keyInterrupt:
			fmt.Fprint(w, "\r\n")
			w.Flush()
			return nil, ErrInterrupt
		case keyEOF:
			fmt.Fprint(w, "\r\n")
			w.Flush()
			return nil, ErrEOF
		}
		w.Flush()

		msg, event := kr.wait(nil)
		if event == eventResize {
			cols = kr.cols
			f.fieldRender(w)
			result = keyNone
			continue
		}
		if msg.err != nil {
			return nil, msg.err
		}
		key = msg.data
		result = f.fieldKey(key, w)
	}
}

// JoinValues returns the values separated by commas, as in the value of a
// MultiSelectInput in a form. Commas and backslashes inside a value are preceded
// by a backslash.
//
//	form.SetValue("extras", ginput.JoinValues("wifi", "parking"))
func JoinValues(values ...string) string {
	escape := strings.NewReplacer(`\`, `\\`, `,`, `\,`)
	escaped := make([]string, len(values))
	for i, v := range values {
		escaped[i] = escape.Replace(v)
	}
	return strings.Join(escaped, ",")
}

// SplitValues returns the values in the value of a MultiSelectInput in a form.
// It is the opposite of JoinValues. An empty string has no values.
//
//	for _, extra := range ginput.SplitValues(results["extras"]) { … }
func SplitValues(s string) []string {
	if s == "" {
		return nil
	}
	var values []string
	var value strings.Builder
	escaped := false
	for _, r := range s {
		switch {
		case r == '\\' && !escaped:
			escaped = true
			continue
		case r == ',' && !escaped:
			values = append(values, value.String())
			value.Reset()
		default:
			value.WriteRune(r)
		}
		escaped = false
	}
	return append(values, value.String())
}

// ── formField and listField implementation ────────────────────────────────────

// multiField wraps *MultiSelectInput with its state for use inside a Form.
type multiField struct {
	m         *MultiSelectInput
	marked    []bool // for each option
	newFilter bool   // the next text typed in the list replaces the filter
}

func (f *multiField) fieldInit() { f.mark(f.m.defaults) }

// mark marks only the options with the given values.
func (f *multiField) mark(values []string) {
	f.marked = make([]bool, len(f.m.sel.options))
	for _, v := range values {
		if i := f.m.sel.index(v); i >= 0 {
			f.marked[i] = true
		}
	}
}

// collect returns text(i) for each marked option i.
func (f *multiField) collect(text func(i int) string) []string {
	var texts []string
	for i, marked := range f.marked {
		if marked {
			texts = append(texts, text(i))
		}
	}
	return texts
}

func (f *multiField) values() []string { return f.collect(f.m.sel.value) }

func (f *multiField) labels() string { return strings.Join(f.collect(f.m.sel.label), ", ") }

// boxWidth returns the width of the text in the field.
func (f *multiField) boxWidth() int {
	if f.m.width > 0 {
		return f.m.width
	}
	width := -2
	for _, o := range f.m.sel.options {
		width += 2 + textWidth(o.Label)
	}
	return max(0, min(width, defaultMultiWidth))
}

func (f *multiField) counter() string {
	return fmt.Sprintf(" %d/%d ▼", len(f.values()), len(f.marked))
}

func (f *multiField) fieldRender(w *bufio.Writer) {
	text, width := f.labels(), f.boxWidth()
	if textWidth(text) > width {
		text = cutToWidth(text, width-1) + "…"
	}
	f.m.sel.renderBox(w, text, width, f.counter())
}

func (f *multiField) fieldRenderClean(w *bufio.Writer) { f.m.sel.renderText(w, f.labels()) }
func (f *multiField) fieldValue() string               { return JoinValues(f.values()...) }
func (f *multiField) fieldEmpty() bool                 { return len(f.values()) == 0 }
func (f *multiField) fieldSetValue(val string)         { f.mark(SplitValues(val)) }
func (f *multiField) setLayout(marginLeft, _ int)      { f.m.sel.marginLeft = marginLeft }

func (f *multiField) drawnWidth() int {
	total := len(fmt.Sprint(len(f.marked)))
	return f.m.sel.marginLeft + textWidth(f.m.sel.prompt) + 4 + f.boxWidth() + 2*total + 4
}

func (f *multiField) fieldKey(b []byte, _ *bufio.Writer) keyResult {
	if r, size := utf8.DecodeRune(b); size == len(b) && unicode.IsPrint(r) {
		if len(f.marked) > 0 {
			return keyOpen
		}
		return keyNone
	}
	if result := staticKey(b); result != keyEOF || f.fieldEmpty() {
		return result
	}
	return keyNone
}

func (f *multiField) openBox() *listBox {
	b := newSelectBox(f.m.sel, max(0, indexTrue(f.marked)), f.boxWidth())
	b.marks = append([]bool(nil), f.marked...)
	b.free = true // Enter accepts the marks, whatever the filter
	f.newFilter = false
	return b
}

// indexTrue returns the index of the first true value, or -1.
func indexTrue(values []bool) int {
	for i, v := range values {
		if v {
			return i
		}
	}
	return -1
}

func (f *multiField) boxKey(b *listBox, key []byte) bool {
	switch string(key) {
	case " ":
		if i := b.selected(); i >= 0 {
			b.marks[i] = !b.marks[i]
			f.newFilter = true
		}
	case "\x01": // Ctrl-A
		all := true
		for _, i := range b.matches {
			all = all && b.marks[i]
		}
		for _, i := range b.matches {
			b.marks[i] = !all
		}
		f.newFilter = true
	default:
		if r, size := utf8.DecodeRune(key); size == len(key) && unicode.IsPrint(r) && f.newFilter {
			b.filter = nil
			f.newFilter = false
		} else if string(key) == "\x7f" || string(key) == "\b" { // the user edits this filter
			f.newFilter = false
		}
		return false
	}
	return true
}

func (f *multiField) choose(b *listBox, _ keyResult) bool {
	f.marked = b.marks
	return true
}
