// Package ginput – SelectInput and BoolInput: choose one of several options.
package ginput

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Option is one of the choices of a SelectInput.
type Option struct {
	Value string `json:"value"` // returned as the result
	Label string `json:"label"` // shown to the user
}

// UnmarshalJSON accepts an object with value and label, or a string to use for
// both. If the label is missing, the value is shown.
func (o *Option) UnmarshalJSON(data []byte) error {
	var s string
	if json.Unmarshal(data, &s) == nil {
		*o = Option{Value: s, Label: s}
		return nil
	}
	type plain Option // without this method
	var p struct {
		plain
		Label *string `json:"label"`
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	*o = Option{Value: p.Value, Label: p.Value}
	if p.Label != nil {
		o.Label = *p.Label
	}
	return nil
}

// SelectInput lets the user choose one option of a list. It takes a single row
// and shows the current option:
//
//	Color: < Green > 2/3
//
// Supported keys:
//   - → / Space     : next option (wraps)
//   - ←             : previous option (wraps)
//   - a letter      : next option that starts with it
//   - Home / End    : first / last option
//   - Enter         : confirm
//   - Ctrl-C        : return ErrInterrupt
//   - Ctrl-D        : return ErrEOF
//   - Tab / ↓       : next field (in a Form), next option (standalone)
//   - Shift-Tab / ↑ : previous field (in a Form), previous option (standalone)
//
// For long lists, see WithList.
//
// There is always an option selected, the first one by default. To make the
// user choose, add a first option with an empty value and the rule Required.
type SelectInput struct {
	options     []Option
	prompt      string
	defaultVal  string
	promptColor Color
	inputColor  Color
	in          *os.File
	out         io.Writer
	listRows    int                 // options shown when the list is open; 0 = it does not open
	marginLeft  int                 // left column offset applied by the parent Form
	normalize   func(string) string // applied to values before looking them up
	emptyValue  string              // value that Required rejects
	yesNo       *BoolInput          // the yes/no field that this is part of, if any
}

// NewSelect creates a SelectInput whose options have the same value and label.
// Use WithOption to add options that show a different text.
func NewSelect(values ...string) *SelectInput {
	s := &SelectInput{in: os.Stdin, out: os.Stdout}
	for _, v := range values {
		s.WithOption(v, v)
	}
	return s
}

// WithOption appends an option that returns value and is shown as label.
// Returns the same *SelectInput so calls can be chained.
func (s *SelectInput) WithOption(value, label string) *SelectInput {
	s.options = append(s.options, Option{Value: value, Label: label})
	return s
}

// WithPrompt sets the text displayed before the options.
// Returns the same *SelectInput so calls can be chained.
func (s *SelectInput) WithPrompt(prompt string) *SelectInput {
	s.prompt = prompt
	return s
}

// WithList lets the user open the options as a list, below the field, and filter
// it by typing part of a label. It shows up to rows options at a time (10 if
// rows is 0), or fewer if the terminal is too short.
//
//	Country: < an      > 1/2
//	         > Andorra
//	           France
//
// In a Form, Space or the start of a label open the list, instead of their usual
// effect in the field; without a form it is open from the start. Keys in the list:
//   - text          : filter, ignoring case and accents
//   - Backspace     : delete the last character of the filter (Ctrl-U: all)
//   - ↑ / ↓         : previous / next option (wraps)
//   - PageUp/Down   : previous / next options
//   - Home / End    : first / last option
//   - Enter         : choose the option and close the list
//   - Tab           : the same, and go to the next field (Shift-Tab: previous)
//   - Esc           : close the list without changes
//   - Ctrl-C        : return ErrInterrupt
//
// While the list is open, the other keys of the form have no effect.
// Returns the same *SelectInput so calls can be chained.
func (s *SelectInput) WithList(rows int) *SelectInput {
	if rows <= 0 {
		rows = defaultListRows
	}
	s.listRows = rows
	return s
}

// WithDefault sets the value of the option selected at the start. If there is
// no such option, the first one is selected.
// Returns the same *SelectInput so calls can be chained.
func (s *SelectInput) WithDefault(value string) *SelectInput {
	s.defaultVal = value
	return s
}

// WithPromptColor sets the ANSI color used to render the prompt text.
// Returns the same *SelectInput so calls can be chained.
func (s *SelectInput) WithPromptColor(c Color) *SelectInput {
	s.promptColor = c
	return s
}

// WithInputColor sets the ANSI color used to render the current option.
// Returns the same *SelectInput so calls can be chained.
func (s *SelectInput) WithInputColor(c Color) *SelectInput {
	s.inputColor = c
	return s
}

// WithInput sets the file used for reading keystrokes (default: os.Stdin).
// Must be a *os.File because terminal raw mode requires a file descriptor.
// Returns the same *SelectInput so calls can be chained.
func (s *SelectInput) WithInput(f *os.File) *SelectInput {
	s.in = f
	return s
}

// WithOutput sets the writer used for rendering (default: os.Stdout).
// Returns the same *SelectInput so calls can be chained.
func (s *SelectInput) WithOutput(w io.Writer) *SelectInput {
	s.out = w
	return s
}

// Read puts the terminal into raw mode, lets the user choose, and returns the
// value of the chosen option.
//
// Errors:
//   - ErrInterrupt  when Ctrl-C is pressed.
//   - ErrEOF        when Ctrl-D is pressed.
//   - ErrNotTerminal if the input is not a terminal.
//   - Any OS-level read error.
func (s *SelectInput) Read() (string, error) {
	restore, err := rawMode(s.in)
	if err != nil {
		return "", err
	}
	defer restore()

	w := bufio.NewWriter(s.out)
	f := &selectField{s: s, current: s.defaultIndex()}
	kr := newKeyReader(s.in)
	defer kr.close()
	s.render(w, f.current)
	w.Flush()

	cols := kr.cols
	host := soloHost(w, kr, f, &cols, func() { s.render(w, f.current) })
	open := s.listRows > 0 && len(s.options) > 0
	for {
		var key []byte
		result := keyOpen
		if !open {
			msg, event := kr.wait(nil)
			if event == eventResize {
				cols = kr.cols
				s.render(w, f.current)
				w.Flush()
				continue
			}
			if msg.err != nil {
				return "", msg.err
			}
			key = msg.data
			result = s.handleKey(key, &f.current, w)
		}
		open = false
		if result == keyOpen {
			if result, err = openList(w, kr, f, key, host); err != nil {
				return "", err
			}
			if result == keyNext || result == keyPrev { // there is no other field
				result = keyConfirm
			}
		}
		switch result {
		case keyConfirm:
			s.renderClean(w, f.current)
			fmt.Fprint(w, "\r\n")
			w.Flush()
			return s.value(f.current), nil
		case keyInterrupt:
			fmt.Fprint(w, "\r\n")
			w.Flush()
			return "", ErrInterrupt
		case keyEOF:
			fmt.Fprint(w, "\r\n")
			w.Flush()
			return "", ErrEOF
		case keyDown, keyNext:
			s.move(w, &f.current, 1)
		case keyUp, keyPrev:
			s.move(w, &f.current, -1)
		}
		w.Flush()
	}
}

// ── internal helpers ──────────────────────────────────────────────────────────

// index returns the index of the option with the given value, or -1.
func (s *SelectInput) index(value string) int {
	if s.normalize != nil {
		value = s.normalize(value)
	}
	for i, o := range s.options {
		if o.Value == value {
			return i
		}
	}
	return -1
}

func (s *SelectInput) defaultIndex() int { return max(s.index(s.defaultVal), 0) }

func (s *SelectInput) value(i int) string {
	if len(s.options) == 0 {
		return ""
	}
	return s.options[i].Value
}

func (s *SelectInput) label(i int) string {
	if len(s.options) == 0 {
		return ""
	}
	return s.options[i].Label
}

// labelWidth returns the width of the widest label.
func (s *SelectInput) labelWidth() int {
	width := 0
	for _, o := range s.options {
		width = max(width, textWidth(o.Label))
	}
	return width
}

// counter returns the position shown after the option, e.g. " 2/5". With one or
// two options it would not help.
func (s *SelectInput) counter(i int) string {
	if s.listRows > 0 {
		return fmt.Sprintf(" %d/%d ▼", i+1, len(s.options))
	}
	if len(s.options) <= 2 {
		return ""
	}
	return fmt.Sprintf(" %d/%d", i+1, len(s.options))
}

// render draws the prompt and the current option, with the cursor on its label.
func (s *SelectInput) render(w *bufio.Writer, current int) {
	s.renderBox(w, s.label(current), s.labelWidth(), s.counter(current))
}

// renderBox draws the prompt and the field with the given text, in a space of
// width columns, and counter. It leaves the cursor at the start of the text.
func (s *SelectInput) renderBox(w *bufio.Writer, text string, width int, counter string) {
	fmt.Fprint(w, "\r\033[K", noWrap)
	if s.marginLeft > 0 {
		fmt.Fprintf(w, "\033[%dC", s.marginLeft)
	}
	colorWrap(w, s.promptColor, s.prompt)
	fill := strings.Repeat(" ", max(0, width-textWidth(text)))
	colorWrap(w, s.inputColor, "< \033[4m"+text+fill+"\033[24m >")
	if counter != "" {
		colorWrap(w, "\033[2m", counter)
	}
	fmt.Fprint(w, wrap)
	fmt.Fprintf(w, "\r\033[%dC", s.marginLeft+textWidth(s.prompt)+2)
}

// renderClean draws only the prompt and the label of the current option.
func (s *SelectInput) renderClean(w *bufio.Writer, current int) {
	s.renderText(w, s.label(current))
}

// renderText draws only the prompt and text.
func (s *SelectInput) renderText(w *bufio.Writer, text string) {
	fmt.Fprint(w, "\r\033[K")
	if s.marginLeft > 0 {
		fmt.Fprintf(w, "\033[%dC", s.marginLeft)
	}
	colorWrap(w, s.promptColor, s.prompt)
	colorWrap(w, s.inputColor, text)
}

// move selects the option delta positions away, wrapping, and draws it.
func (s *SelectInput) move(w *bufio.Writer, current *int, delta int) {
	if n := len(s.options); n > 0 {
		*current = (*current + delta + n) % n
		s.render(w, *current)
	}
}

// find selects the next option whose label starts with r, ignoring case.
func (s *SelectInput) find(w *bufio.Writer, current *int, r rune) {
	n := len(s.options)
	for i := 1; i <= n; i++ {
		idx := (*current + i) % n
		first, _ := utf8.DecodeRuneInString(s.options[idx].Label)
		if unicode.ToLower(first) == unicode.ToLower(r) {
			*current = idx
			s.render(w, idx)
			return
		}
	}
}

// handleKey processes one key and updates the index of the current option.
func (s *SelectInput) handleKey(b []byte, current *int, w *bufio.Writer) keyResult {
	if s.listRows > 0 && len(s.options) > 0 {
		if r, size := utf8.DecodeRune(b); size == len(b) && unicode.IsPrint(r) {
			return keyOpen
		}
	}
	switch string(b) {
	case "\r", "\n":
		return keyConfirm
	case "\x03":
		return keyInterrupt
	case "\x04":
		return keyEOF
	case "\t":
		return keyNext
	case "\x1b[Z":
		return keyPrev
	case "\x1b[A":
		return keyUp
	case "\x1b[B":
		return keyDown
	case "\x1b[C", " ":
		s.move(w, current, 1)
	case "\x1b[D":
		s.move(w, current, -1)
	case "\x1b[H", "\x1b[1~":
		s.move(w, current, -*current)
	case "\x1b[F", "\x1b[4~":
		s.move(w, current, len(s.options)-1-*current)
	default:
		if r, size := utf8.DecodeRune(b); size == len(b) && unicode.IsPrint(r) {
			s.find(w, current, r)
		}
	}
	return keyNone
}

// ── formField implementation ──────────────────────────────────────────────────

// selectField wraps *SelectInput with its state for use inside a Form.
type selectField struct {
	s       *SelectInput
	current int
}

func (f *selectField) fieldInit()                       { f.current = f.s.defaultIndex() }
func (f *selectField) fieldRender(w *bufio.Writer)      { f.s.render(w, f.current) }
func (f *selectField) fieldRenderClean(w *bufio.Writer) { f.s.renderClean(w, f.current) }
func (f *selectField) fieldValue() string               { return f.s.value(f.current) }
func (f *selectField) fieldEmpty() bool                 { return f.fieldValue() == f.s.emptyValue }
func (f *selectField) setLayout(marginLeft, _ int)      { f.s.marginLeft = marginLeft }

func (f *selectField) openBox() *listBox { return newSelectBox(f.s, f.current, f.s.labelWidth()) }

func (f *selectField) boxKey(*listBox, []byte) bool { return false }

func (f *selectField) choose(b *listBox, _ keyResult) bool {
	f.current = b.selected()
	return true
}

// newSelectBox returns the open list of s, with the option at index current. The
// filter is shown in a space of width columns.
func newSelectBox(s *SelectInput, current, width int) *listBox {
	var labels []string
	for _, o := range s.options {
		labels = append(labels, o.Label)
	}
	start := s.marginLeft + textWidth(s.prompt)
	b := &listBox{
		drawFirst: func(w *bufio.Writer, filter, counter string, _ int) (column, drawn int) {
			s.renderBox(w, filter, width, counter)
			return start + 2 + textWidth(filter), start + 4 + width + textWidth(counter)
		},
		indent:     start,
		inputColor: s.inputColor,
		maxRows:    min(s.listRows, len(s.options)),
		maxFilter:  min(width, s.labelWidth()), // a filter wider than the labels cannot match
	}
	b.setOptions(labels, nil, current)
	return b
}

func (f *selectField) fieldKey(b []byte, w *bufio.Writer) keyResult {
	return f.s.handleKey(b, &f.current, w)
}

func (f *selectField) fieldSetValue(val string) {
	if i := f.s.index(val); i >= 0 {
		f.current = i
	}
}

func (f *selectField) drawnWidth() int {
	last := len(f.s.options) - 1
	return f.s.marginLeft + textWidth(f.s.prompt) + 4 + f.s.labelWidth() + textWidth(f.s.counter(last))
}

// ── BoolInput ─────────────────────────────────────────────────────────────────

// BoolInput is a yes/no question. It works like a SelectInput with two options:
// the arrows and Space change the answer, and so do the first letters of the
// labels (Y and N by default). In a Form its value is "true" or "false".
type BoolInput struct {
	sel      *SelectInput
	ownLabel [2]bool // the labels of yes and no were set for this field
}

// NewBool creates a BoolInput that shows Yes and No, with No selected.
func NewBool() *BoolInput {
	sel := NewSelect().WithOption("true", "Yes").WithOption("false", "No").WithDefault("false")
	sel.emptyValue = "false"
	sel.normalize = func(value string) string { // accept the forms of strconv.ParseBool
		if v, err := strconv.ParseBool(value); err == nil {
			return strconv.FormatBool(v)
		}
		return value
	}
	b := &BoolInput{sel: sel}
	sel.yesNo = b
	return b
}

// WithLabels sets the texts shown for true and false. In a form, WithMessages
// changes those of all fields without their own.
// Returns the same *BoolInput so calls can be chained.
func (b *BoolInput) WithLabels(yes, no string) *BoolInput {
	b.sel.options[0].Label, b.sel.options[1].Label = yes, no
	b.ownLabel = [2]bool{true, true}
	return b
}

// WithPrompt sets the text displayed before the answer.
// Returns the same *BoolInput so calls can be chained.
func (b *BoolInput) WithPrompt(prompt string) *BoolInput {
	b.sel.WithPrompt(prompt)
	return b
}

// WithDefault sets the answer selected at the start.
// Returns the same *BoolInput so calls can be chained.
func (b *BoolInput) WithDefault(v bool) *BoolInput {
	b.sel.WithDefault(strconv.FormatBool(v))
	return b
}

// WithPromptColor sets the ANSI color used to render the prompt text.
// Returns the same *BoolInput so calls can be chained.
func (b *BoolInput) WithPromptColor(c Color) *BoolInput {
	b.sel.WithPromptColor(c)
	return b
}

// WithInputColor sets the ANSI color used to render the answer.
// Returns the same *BoolInput so calls can be chained.
func (b *BoolInput) WithInputColor(c Color) *BoolInput {
	b.sel.WithInputColor(c)
	return b
}

// WithInput sets the file used for reading keystrokes (default: os.Stdin).
// Returns the same *BoolInput so calls can be chained.
func (b *BoolInput) WithInput(f *os.File) *BoolInput {
	b.sel.WithInput(f)
	return b
}

// WithOutput sets the writer used for rendering (default: os.Stdout).
// Returns the same *BoolInput so calls can be chained.
func (b *BoolInput) WithOutput(w io.Writer) *BoolInput {
	b.sel.WithOutput(w)
	return b
}

// Read asks the question and returns the answer. The errors are the same as in
// SelectInput.Read.
func (b *BoolInput) Read() (bool, error) {
	v, err := b.sel.Read()
	return v == "true", err
}
