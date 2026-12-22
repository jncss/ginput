// Package ginput – DateInput: a date typed over a fixed format.
package ginput

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode"

	"golang.org/x/term"
)

// isoDate is the layout of date values: in results, SetValue and JSON.
const isoDate = "2006-01-02"

// DateInput is a field to type a date. The separators are always shown, and only
// the digits are typed:
//
//	Date: 24/12/YYYY
//
// Supported keys:
//   - 0-9           : write a digit over the current one
//   - / - . Space   : finish the day or month, so that "3/" is 03
//   - ← / →         : previous / next digit
//   - Home / End    : start / end of the field
//   - Backspace     : delete the previous digit
//   - Delete        : delete the current digit
//   - Ctrl-U        : clear the field
//   - Enter         : confirm
//   - Ctrl-C        : return ErrInterrupt
//   - Ctrl-D        : return ErrEOF (only when the field is empty)
//   - Tab / ↓       : next field (Form only)
//   - Shift-Tab / ↑ : previous field (Form only)
//
// The field can be left empty, but an incomplete date, one that does not exist,
// or one outside the limits is not accepted: a Form shows a message on submit,
// as with a Rule, and Read shows it next to the field.
//
// In a Form the value is always written YYYY-MM-DD, whatever the format on the
// screen. It is empty if the field is empty or does not have a real date yet.
type DateInput struct {
	format      dateFormat
	prompt      string
	brackets    bool
	placeholder rune   // 0 = the letters of the format
	defaultVal  string // like min and max, YYYY-MM-DD or empty
	min, max    string
	message     string // replaces the messages for invalid dates if not empty
	promptColor Color
	inputColor  Color
	in          *os.File
	out         io.Writer
	marginLeft  int // left column offset applied by the parent Form
}

// NewDate creates a DateInput that shows the date like format, where DD, MM and
// YYYY are the day, month and year: "DD/MM/YYYY", "YYYY-MM-DD"… Each of them
// must appear once; otherwise it panics.
func NewDate(format string) *DateInput {
	f, err := parseDateFormat(format)
	if err != nil {
		panic("ginput: NewDate: " + err.Error())
	}
	return &DateInput{format: f, in: os.Stdin, out: os.Stdout}
}

// WithPrompt sets the text displayed before the date.
// Returns the same *DateInput so calls can be chained.
func (d *DateInput) WithPrompt(prompt string) *DateInput {
	d.prompt = prompt
	return d
}

// WithBrackets surrounds the field with '[' and ']'.
// Returns the same *DateInput so calls can be chained.
func (d *DateInput) WithBrackets() *DateInput {
	d.brackets = true
	return d
}

// WithPlaceholder sets the character shown for the missing digits, instead of
// the letters of the format. It must take one column.
// Returns the same *DateInput so calls can be chained.
func (d *DateInput) WithPlaceholder(r rune) *DateInput {
	if runeWidth(r) == 1 {
		d.placeholder = r
	}
	return d
}

// WithDefault sets the initial date. Only the year, month and day of t are used.
// The zero time leaves the field empty.
// Returns the same *DateInput so calls can be chained.
func (d *DateInput) WithDefault(t time.Time) *DateInput {
	d.defaultVal = formatISO(t)
	return d
}

// WithMin sets the first date accepted. The zero time removes the limit.
// Returns the same *DateInput so calls can be chained.
func (d *DateInput) WithMin(t time.Time) *DateInput {
	d.min = formatISO(t)
	return d
}

// WithMax sets the last date accepted. The zero time removes the limit.
// Returns the same *DateInput so calls can be chained.
func (d *DateInput) WithMax(t time.Time) *DateInput {
	d.max = formatISO(t)
	return d
}

// WithMessage sets the text shown when the date is not accepted, whatever the
// reason. To translate the messages of all fields of a form, see WithMessages.
// Returns the same *DateInput so calls can be chained.
func (d *DateInput) WithMessage(text string) *DateInput {
	d.message = text
	return d
}

// WithPromptColor sets the ANSI color used to render the prompt text.
// Returns the same *DateInput so calls can be chained.
func (d *DateInput) WithPromptColor(c Color) *DateInput {
	d.promptColor = c
	return d
}

// WithInputColor sets the ANSI color used to render the date.
// Returns the same *DateInput so calls can be chained.
func (d *DateInput) WithInputColor(c Color) *DateInput {
	d.inputColor = c
	return d
}

// WithInput sets the file used for reading keystrokes (default: os.Stdin).
// Must be a *os.File because terminal raw mode requires a file descriptor.
// Returns the same *DateInput so calls can be chained.
func (d *DateInput) WithInput(f *os.File) *DateInput {
	d.in = f
	return d
}

// WithOutput sets the writer used for rendering (default: os.Stdout).
// Returns the same *DateInput so calls can be chained.
func (d *DateInput) WithOutput(w io.Writer) *DateInput {
	d.out = w
	return d
}

// Read puts the terminal into raw mode and reads a date, returned as midnight
// UTC. If the field is left empty it returns the zero time (see time.IsZero).
//
// Errors:
//   - ErrInterrupt  when Ctrl-C is pressed.
//   - ErrEOF        when Ctrl-D is pressed with an empty field.
//   - Any OS-level read error.
func (d *DateInput) Read() (time.Time, error) {
	fd := int(d.in.Fd())
	oldState, err := term.MakeRaw(fd)
	if err != nil {
		return time.Time{}, fmt.Errorf("ginput: make raw: %w", err)
	}
	defer term.Restore(fd, oldState) //nolint:errcheck

	w := bufio.NewWriter(d.out)
	f := &dateField{d: d}
	f.fieldInit()
	message := ""
	kr := newKeyReader(d.in)
	defer kr.close()
	d.render(w, f.value, "")
	w.Flush()

	for {
		msg, event := kr.wait(nil)
		if event == eventResize {
			d.render(w, f.value, message)
			w.Flush()
			continue
		}
		if msg.err != nil {
			return time.Time{}, msg.err
		}
		if message != "" { // the previous complaint no longer applies
			message = ""
			d.render(w, f.value, "")
		}
		switch f.fieldKey(msg.data, w) {
		case keyConfirm:
			if message = f.fieldCheck(englishMessages); message != "" {
				d.render(w, f.value, message)
				break
			}
			d.renderClean(w, f.value)
			fmt.Fprint(w, "\r\n")
			w.Flush()
			t, _ := time.Parse(isoDate, f.fieldValue()) // zero if empty
			return t, nil
		case keyInterrupt:
			fmt.Fprint(w, "\r\n")
			w.Flush()
			return time.Time{}, ErrInterrupt
		case keyEOF:
			fmt.Fprint(w, "\r\n")
			w.Flush()
			return time.Time{}, ErrEOF
		}
		w.Flush()
	}
}

// ── internal helpers ──────────────────────────────────────────────────────────

const dateDigits = 8 // DD + MM + YYYY

// datePart is the day, month or year: size digits starting at digit start.
type datePart struct{ start, size int }

// dateFormat is a parsed format.
type dateFormat struct {
	text             []rune
	digit            []int // for each rune of text, the digit shown there or -1
	day, month, year datePart
}

func parseDateFormat(format string) (dateFormat, error) {
	var f dateFormat
	digits := 0
	for rest := format; rest != ""; {
		var part *datePart
		size := 2
		switch {
		case strings.HasPrefix(rest, "DD"):
			part = &f.day
		case strings.HasPrefix(rest, "MM"):
			part = &f.month
		case strings.HasPrefix(rest, "YYYY"):
			part, size = &f.year, 4
		default:
			r := []rune(rest)[0]
			if strings.ContainsRune("DMY", r) || !unicode.IsPrint(r) {
				return f, fmt.Errorf("invalid date format %q", format)
			}
			f.text = append(f.text, r)
			f.digit = append(f.digit, -1)
			rest = rest[len(string(r)):]
			continue
		}
		if part.size > 0 {
			return f, fmt.Errorf("invalid date format %q: %s is repeated", format, rest[:size])
		}
		*part = datePart{start: digits, size: size}
		for _, r := range rest[:size] {
			f.text = append(f.text, r)
			f.digit = append(f.digit, digits)
			digits++
		}
		rest = rest[size:]
	}
	if digits != dateDigits {
		return f, fmt.Errorf("invalid date format %q: want DD, MM and YYYY", format)
	}
	return f, nil
}

// show writes a YYYY-MM-DD date in this format.
func (f *dateFormat) show(iso string) string {
	return strings.NewReplacer("YYYY", iso[:4], "MM", iso[5:7], "DD", iso[8:]).Replace(string(f.text))
}

// dateValue is the editing state: the digits in the order of the format, with 0
// for the missing ones, and the digit under the cursor (dateDigits = the end).
type dateValue struct {
	digits [dateDigits]byte
	cursor int
}

func (v *dateValue) empty() bool { return v.digits == [dateDigits]byte{} }

func (v *dateValue) part(p datePart) []byte { return v.digits[p.start : p.start+p.size] }

// iso returns the date as YYYY-MM-DD, or "" if it is not complete or does not
// exist.
func (v *dateValue) iso(f *dateFormat) string {
	s := fmt.Sprintf("%s-%s-%s", v.part(f.year), v.part(f.month), v.part(f.day))
	if _, err := time.Parse(isoDate, s); err != nil {
		return ""
	}
	return s
}

// pad completes a day or month that has a single digit.
func (v *dateValue) pad(p datePart) {
	if d := v.part(p); p.size == 2 && (d[0] == 0) != (d[1] == 0) {
		d[0], d[1] = '0', d[0]+d[1] // one of them is 0
	}
}

// leave completes the day and month and moves the cursor to where the user will
// want it next: the first missing digit, or the start to type another date.
func (v *dateValue) leave(f *dateFormat) {
	v.pad(f.day)
	v.pad(f.month)
	v.cursor = 0
	if !v.empty() {
		for i, d := range v.digits {
			if d == 0 {
				v.cursor = i
				return
			}
		}
	}
}

// parseDateValue checks a date from a JSON definition: YYYY-MM-DD or "today".
func parseDateValue(s string) (string, error) {
	if s == "today" {
		return time.Now().Format(isoDate), nil
	}
	if _, err := time.Parse(isoDate, s); err != nil {
		return "", fmt.Errorf("invalid date %q (want YYYY-MM-DD or \"today\")", s)
	}
	return s, nil
}

func formatISO(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(isoDate)
}

// render draws the prompt and the date, followed by message if not empty, and
// leaves the cursor on the current digit.
func (d *DateInput) render(w *bufio.Writer, v dateValue, message string) {
	fmt.Fprint(w, "\r\033[K", noWrap)
	if d.marginLeft > 0 {
		fmt.Fprintf(w, "\033[%dC", d.marginLeft)
	}
	colorWrap(w, d.promptColor, d.prompt)
	left, right := "", ""
	if d.brackets {
		left, right = "[", "]"
	}
	var sb strings.Builder
	column := textWidth(string(d.format.text)) // of the cursor
	for i, r := range d.format.text {
		n := d.format.digit[i]
		if n == v.cursor {
			column = textWidth(string(d.format.text[:i]))
		}
		switch {
		case n < 0:
			sb.WriteRune(r)
		case v.digits[n] != 0:
			sb.WriteByte(v.digits[n])
		default:
			if d.placeholder != 0 {
				r = d.placeholder
			}
			sb.WriteString("\033[2m" + string(r) + "\033[22m")
		}
	}
	colorWrap(w, d.inputColor, left+"\033[4m"+sb.String()+"\033[24m"+right)
	if message != "" {
		fmt.Fprint(w, "  ", message)
	}
	fmt.Fprint(w, wrap, "\r")
	if column += d.marginLeft + textWidth(d.prompt) + len(left); column > 0 {
		fmt.Fprintf(w, "\033[%dC", column)
	}
}

// renderClean draws only the prompt and the date, if there is one.
func (d *DateInput) renderClean(w *bufio.Writer, v dateValue) {
	fmt.Fprint(w, "\r\033[K")
	if d.marginLeft > 0 {
		fmt.Fprintf(w, "\033[%dC", d.marginLeft)
	}
	colorWrap(w, d.promptColor, d.prompt)
	if iso := v.iso(&d.format); iso != "" {
		colorWrap(w, d.inputColor, d.format.show(iso))
	}
}

// handleKey processes one key and updates v.
func (d *DateInput) handleKey(b []byte, v *dateValue, w *bufio.Writer) keyResult {
	result := keyNone
	switch string(b) {
	case "\x03":
		return keyInterrupt
	case "\x04":
		if v.empty() {
			return keyEOF
		}
		return keyNone
	case "\r", "\n":
		result = keyConfirm
	case "\t":
		result = keyNext
	case "\x1b[Z":
		result = keyPrev
	case "\x1b[A":
		result = keyUp
	case "\x1b[B":
		result = keyDown
	case "\x1b[C":
		v.cursor = min(v.cursor+1, dateDigits)
	case "\x1b[D":
		v.cursor = max(v.cursor-1, 0)
	case "\x1b[H", "\x1b[1~":
		v.cursor = 0
	case "\x1b[F", "\x1b[4~":
		v.cursor = dateDigits
	case "\x7f", "\b":
		if v.cursor > 0 {
			v.cursor--
			v.digits[v.cursor] = 0
		}
	case "\x1b[3~":
		if v.cursor < dateDigits {
			v.digits[v.cursor] = 0
		}
	case "\x15": // Ctrl-U
		*v = dateValue{}
	case "/", "-", ".", " ":
		for _, p := range []datePart{d.format.day, d.format.month} {
			// At the start there is nothing to finish: the cursor got there by
			// itself after the last digit of the previous part.
			if v.cursor == p.start+1 {
				v.pad(p)
				v.cursor = p.start + p.size
			}
		}
	default:
		if len(b) != 1 || b[0] < '0' || b[0] > '9' || v.cursor == dateDigits {
			return keyNone
		}
		for _, p := range []datePart{d.format.day, d.format.month, d.format.year} {
			if v.cursor == p.start { // typing it again: forget the old digits
				copy(v.part(p), make([]byte, p.size))
			}
		}
		v.digits[v.cursor] = b[0]
		v.cursor++
	}
	if result != keyNone {
		v.leave(&d.format)
	}
	d.render(w, *v, "")
	return result
}

// ── formField implementation ──────────────────────────────────────────────────

// dateField wraps *DateInput with its state for use inside a Form.
type dateField struct {
	d     *DateInput
	value dateValue
}

func (f *dateField) fieldInit() {
	f.value = dateValue{}
	f.fieldSetValue(f.d.defaultVal)
}

func (f *dateField) fieldRender(w *bufio.Writer)      { f.d.render(w, f.value, "") }
func (f *dateField) fieldRenderClean(w *bufio.Writer) { f.d.renderClean(w, f.value) }
func (f *dateField) fieldValue() string               { return f.value.iso(&f.d.format) }
func (f *dateField) fieldEmpty() bool                 { return f.value.empty() }
func (f *dateField) setLayout(marginLeft, _ int)      { f.d.marginLeft = marginLeft }

func (f *dateField) fieldKey(b []byte, w *bufio.Writer) keyResult {
	return f.d.handleKey(b, &f.value, w)
}

// fieldSetValue accepts YYYY-MM-DD, or "" to clear the field.
func (f *dateField) fieldSetValue(val string) {
	if val == "" {
		f.value = dateValue{}
		return
	}
	if _, err := time.Parse(isoDate, val); err != nil || val == f.fieldValue() {
		return
	}
	f.value = dateValue{}
	copy(f.value.part(f.d.format.year), val[:4])
	copy(f.value.part(f.d.format.month), val[5:7])
	copy(f.value.part(f.d.format.day), val[8:])
}

// fieldCheck returns why the date is not acceptable, or "" if it is.
func (f *dateField) fieldCheck(m Messages) string {
	f.value.leave(&f.d.format) // the submit key can be pressed in the middle
	iso, message := f.fieldValue(), ""
	switch {
	case f.fieldEmpty():
	case iso == "":
		message = fillIn(m.Date, "format", string(f.d.format.text))
	case f.d.min != "" && iso < f.d.min:
		message = fillIn(m.DateMin, "date", f.d.format.show(f.d.min))
	case f.d.max != "" && iso > f.d.max:
		message = fillIn(m.DateMax, "date", f.d.format.show(f.d.max))
	}
	if message != "" && f.d.message != "" {
		message = f.d.message
	}
	return message
}

func (f *dateField) drawnWidth() int {
	width := f.d.marginLeft + textWidth(f.d.prompt) + textWidth(string(f.d.format.text))
	if f.d.brackets {
		width += 2
	}
	return width
}
