// Package ginput provides a single-line text input widget for text terminals.
//
// It puts the terminal into raw mode, enforces a maximum rune count, and
// supports basic line-editing keys:
//
//   - Enter           – confirm input
//   - Ctrl-C          – return ErrInterrupt
//   - Ctrl-D          – return ErrEOF (only on empty input)
//   - Backspace       – delete character before the cursor
//   - Delete          – delete character under the cursor
//   - ← / →           – move cursor left / right
//   - Home / Ctrl-A   – move cursor to start
//   - End  / Ctrl-E   – move cursor to end
//   - Ctrl-K          – delete from cursor to end of line
//   - Ctrl-U          – delete the entire line
package ginput

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"golang.org/x/term"
)

// Sentinel errors returned by Read.
var (
	// ErrInterrupt is returned when the user presses Ctrl-C, or Esc in a form
	// with WithEscCancel.
	ErrInterrupt = errors.New("interrupted")
	// ErrEOF is returned when the user presses Ctrl-D on an empty line.
	ErrEOF = errors.New("EOF")
	// ErrNotTerminal is returned when the input is not a terminal, so there is
	// nobody to answer: it is redirected, or the program runs from cron, a
	// service, a pipeline… Nothing is read or drawn.
	ErrNotTerminal = errors.New("ginput: input is not a terminal")
)

// rawMode puts a terminal into raw mode and returns a function to restore it.
func rawMode(in *os.File) (restore func(), err error) {
	fd := int(in.Fd())
	if !term.IsTerminal(fd) {
		return nil, ErrNotTerminal
	}
	state, err := term.MakeRaw(fd)
	if err != nil {
		return nil, fmt.Errorf("ginput: make raw: %w", err)
	}
	return func() { term.Restore(fd, state) }, nil //nolint:errcheck
}

// Color is an ANSI terminal color / SGR style attribute.
// The zero value (empty string) means "no color, use the terminal default".
// Use the predefined Color* constants or Color256 for 256-color entries.
type Color string

// colorReset is the ANSI escape sequence that resets all SGR attributes.
const colorReset = "\033[0m"

// While a field is drawn, automatic line wrap is disabled: on a terminal too
// narrow for it, the field must be cut instead of using more than one row.
const (
	noWrap = "\033[?7l"
	wrap   = "\033[?7h"
)

// Predefined foreground colors (standard ANSI 16-color palette).
const (
	ColorDefault Color = "" // no escape sequence; terminal default
	ColorBold    Color = "\033[1m"

	ColorBlack   Color = "\033[30m"
	ColorRed     Color = "\033[31m"
	ColorGreen   Color = "\033[32m"
	ColorYellow  Color = "\033[33m"
	ColorBlue    Color = "\033[34m"
	ColorMagenta Color = "\033[35m"
	ColorCyan    Color = "\033[36m"
	ColorWhite   Color = "\033[37m"

	ColorBrightBlack   Color = "\033[90m"
	ColorBrightRed     Color = "\033[91m"
	ColorBrightGreen   Color = "\033[92m"
	ColorBrightYellow  Color = "\033[93m"
	ColorBrightBlue    Color = "\033[94m"
	ColorBrightMagenta Color = "\033[95m"
	ColorBrightCyan    Color = "\033[96m"
	ColorBrightWhite   Color = "\033[97m"
)

// Color256 returns the foreground Color for a 256-color palette entry (0–255).
func Color256(n int) Color { return Color(fmt.Sprintf("\033[38;5;%dm", n)) }

// truncateLine truncates s to at most maxCols terminal columns.
// If maxCols <= 0 the string is returned unchanged.
func truncateLine(s string, maxCols int) string {
	if maxCols <= 0 {
		return s
	}
	return cutToWidth(s, maxCols)
}

// colorWrap writes c's escape code, the text s, and the reset sequence to w.
// When c is ColorDefault (empty string) it just writes s with no escape codes.
func colorWrap(w io.Writer, c Color, s string) {
	if c == "" {
		fmt.Fprint(w, s)
		return
	}
	fmt.Fprint(w, string(c))
	fmt.Fprint(w, s)
	fmt.Fprint(w, colorReset)
}

// keyResult is the signal returned by handleKey to the calling read loop.
type keyResult int

const (
	keyNone      keyResult = iota
	keyConfirm             // Enter – confirm the current value
	keyInterrupt           // Ctrl-C – abort
	keyEOF                 // Ctrl-D on empty buffer
	keyNext                // Tab – move to the next field (Form only)
	keyPrev                // Shift-Tab – move to the previous field (Form only)
	keyUp                  // ↑ arrow – move to the previous field (Form only)
	keyDown                // ↓ arrow – move to the next field (Form only)
	keyOpen                // open the list of the field
)

// Input is a single-line text input field that limits the number of runes
// the user may enter to a configurable maximum.
type Input struct {
	maxLen       int
	width        int    // columns of the field; 0 = maxLen
	hint         string // shown after the field, dimmed
	note         string // shown after the hint
	prompt       string
	defaultVal   string
	mask         rune                    // 0 means no masking
	placeholder  rune                    // fill char for empty positions; 0 = continuous underline (default)
	showField    bool                    // show placeholder chars up to maxLen
	showBrackets bool                    // surround the field with '[' and ']'
	validator    func(rune, []rune) bool // optional per-rune validator
	promptColor  Color                   // ANSI color for the prompt text
	inputColor   Color                   // ANSI color for the editable area
	in           *os.File                // input source (default os.Stdin)
	out          io.Writer               // output destination (default os.Stdout)
	marginLeft   int                     // left column offset applied by the parent Form
	cols         int                     // terminal width; 0 = unknown
}

// New returns an Input that accepts at most maxLen runes.
// maxLen must be >= 1.
func New(maxLen int) *Input {
	if maxLen < 1 {
		maxLen = 1
	}
	return &Input{
		maxLen:    maxLen,
		showField: true,
		in:        os.Stdin,
		out:       os.Stdout,
	}
}

// WithPrompt sets the text displayed before the editable area.
// Returns the same *Input so calls can be chained.
func (inp *Input) WithPrompt(prompt string) *Input {
	inp.prompt = prompt
	return inp
}

// WithMask sets the rune printed in place of every typed character (e.g. '*'
// for password fields).  Pass 0 to disable masking (the default).
// Returns the same *Input so calls can be chained.
func (inp *Input) WithMask(mask rune) *Input {
	inp.mask = mask
	return inp
}

// WithField enables the fixed-width field display: the input area always
// occupies at least maxLen columns, with typed characters followed by a
// continuous underline for the remaining columns (or a custom rune if
// WithPlaceholder has been called). It grows if wide characters, such as CJK
// or emoji, need more than that.
// Returns the same *Input so calls can be chained.
func (inp *Input) WithField() *Input {
	inp.showField = true
	return inp
}

// WithBrackets surrounds the input field with '[' and ']' delimiters.
// It implicitly enables the fixed-width field display (same as WithField).
// Returns the same *Input so calls can be chained.
func (inp *Input) WithBrackets() *Input {
	inp.showBrackets = true
	inp.showField = true
	return inp
}

// WithDefault sets the initial value pre-filled in the input field.
// The user can edit or delete it before confirming.
// If the value is longer than maxLen it is truncated to maxLen runes.
// Returns the same *Input so calls can be chained.
func (inp *Input) WithDefault(val string) *Input {
	runes := []rune(val)
	if len(runes) > inp.maxLen {
		runes = runes[:inp.maxLen]
	}
	inp.defaultVal = string(runes)
	return inp
}

// WithPlaceholder sets the rune used to fill empty positions when field display
// is active. By default (when this method is not called) empty positions are
// rendered as a continuous ANSI underline on spaces, which looks like a solid
// underline bar. Pass any rune (e.g. '·' or '_') to use a literal character
// instead.
// Returns the same *Input so calls can be chained.
func (inp *Input) WithPlaceholder(r rune) *Input {
	inp.placeholder = r
	return inp
}

// WithValidator sets a function called before each character is inserted.
// If it returns false the character is silently rejected.
// The function receives the candidate rune and the current buffer contents.
// When a character is inserted before others, the function is also called for
// each of those with the text that would then precede it, and the insertion is
// rejected if it makes any of them invalid (e.g. a digit before a minus sign).
// Returns the same *Input so calls can be chained.
func (inp *Input) WithValidator(fn func(rune, []rune) bool) *Input {
	inp.validator = fn
	return inp
}

// WithPromptColor sets the ANSI color used to render the prompt text.
// Use one of the Color* constants or Color256.
// Returns the same *Input so calls can be chained.
func (inp *Input) WithPromptColor(c Color) *Input {
	inp.promptColor = c
	return inp
}

// WithInputColor sets the ANSI color used to render the editable area
// (brackets, typed characters, and placeholder characters).
// Returns the same *Input so calls can be chained.
func (inp *Input) WithInputColor(c Color) *Input {
	inp.inputColor = c
	return inp
}

// WithInput sets the file used for reading keystrokes (default: os.Stdin).
// Must be a *os.File because terminal raw mode requires a file descriptor.
// Returns the same *Input so calls can be chained.
func (inp *Input) WithInput(f *os.File) *Input {
	inp.in = f
	return inp
}

// WithOutput sets the writer used for rendering the input field (default: os.Stdout).
// Returns the same *Input so calls can be chained.
func (inp *Input) WithOutput(w io.Writer) *Input {
	inp.out = w
	return inp
}

// handleKey processes one key, as delivered by keyReader, for the given mutable
// state. Output is written to w; the caller must flush w.
// Tab returns keyNext; Shift-Tab (ESC[Z) returns keyPrev.
// ↑ arrow (ESC[A) returns keyUp; ↓ arrow (ESC[B) returns keyDown.
func (inp *Input) handleKey(b []byte, buf *[]rune, cursor *int, w *bufio.Writer) keyResult {
	n := len(b)

	switch {
	// ── Confirm ──────────────────────────────────────────────────────────────
	case n == 1 && (b[0] == '\r' || b[0] == '\n'):
		return keyConfirm

	// ── Ctrl-C ───────────────────────────────────────────────────────────────
	case n == 1 && b[0] == 3:
		return keyInterrupt

	// ── Ctrl-D (EOF on empty buffer) ─────────────────────────────────────────
	case n == 1 && b[0] == 4:
		if len(*buf) == 0 {
			return keyEOF
		}

	// ── Tab → next field ─────────────────────────────────────────────────────
	case n == 1 && b[0] == 9:
		return keyNext

	// ── Shift-Tab → previous field: ESC [ Z ──────────────────────────────────
	case n == 3 && b[0] == 27 && b[1] == '[' && b[2] == 'Z':
		return keyPrev

	// ── Backspace ────────────────────────────────────────────────────────────
	case n == 1 && (b[0] == 127 || b[0] == 8):
		if *cursor > 0 {
			*buf = append((*buf)[:*cursor-1], (*buf)[*cursor:]...)
			*cursor--
			inp.redraw(w, *buf, *cursor)
		}

	// ── Ctrl-A → Home ────────────────────────────────────────────────────────
	case n == 1 && b[0] == 1:
		*cursor = 0
		inp.cursorMoved(w, *buf, *cursor)

	// ── Ctrl-E → End ─────────────────────────────────────────────────────────
	case n == 1 && b[0] == 5:
		*cursor = len(*buf)
		inp.cursorMoved(w, *buf, *cursor)

	// ── Ctrl-K → kill to end ─────────────────────────────────────────────────
	case n == 1 && b[0] == 11:
		*buf = (*buf)[:*cursor]
		inp.redraw(w, *buf, *cursor)

	// ── Ctrl-U → kill line ───────────────────────────────────────────────────
	case n == 1 && b[0] == 21:
		*buf = (*buf)[:0]
		*cursor = 0
		inp.redraw(w, *buf, *cursor)

	// ── ANSI escape sequences ─────────────────────────────────────────────────
	case n >= 3 && b[0] == 27 && b[1] == '[':
		switch b[2] {
		case 'A': // ↑ up arrow → previous field
			return keyUp
		case 'B': // ↓ down arrow → next field
			return keyDown
		case 'D': // ← left arrow
			if *cursor > 0 {
				*cursor--
				inp.cursorMoved(w, *buf, *cursor)
			}
		case 'C': // → right arrow
			if *cursor < len(*buf) {
				*cursor++
				inp.cursorMoved(w, *buf, *cursor)
			}
		case 'H': // Home (xterm)
			*cursor = 0
			inp.cursorMoved(w, *buf, *cursor)
		case 'F': // End (xterm)
			*cursor = len(*buf)
			inp.cursorMoved(w, *buf, *cursor)
		case '1': // Home (rxvt: ESC [ 1 ~)
			if n >= 4 && b[3] == '~' {
				*cursor = 0
				inp.cursorMoved(w, *buf, *cursor)
			}
		case '4': // End (rxvt: ESC [ 4 ~)
			if n >= 4 && b[3] == '~' {
				*cursor = len(*buf)
				inp.cursorMoved(w, *buf, *cursor)
			}
		case '3': // Delete key: ESC [ 3 ~
			if n >= 4 && b[3] == '~' && *cursor < len(*buf) {
				*buf = append((*buf)[:*cursor], (*buf)[*cursor+1:]...)
				inp.redraw(w, *buf, *cursor)
			}
		}

	// ── Regular printable character ───────────────────────────────────────────
	default:
		if len(*buf) < inp.maxLen {
			r, size := utf8.DecodeRune(b)
			if r != utf8.RuneError && size > 0 && r >= 32 {
				if inp.accepts(r, *buf, *cursor) {
					*buf = append(*buf, 0)
					copy((*buf)[*cursor+1:], (*buf)[*cursor:])
					(*buf)[*cursor] = r
					*cursor++
					inp.redraw(w, *buf, *cursor)
				}
			}
		}
	}
	return keyNone
}

// Read puts the terminal into raw mode and reads a line of at most maxLen
// runes.  The entered text is returned when the user presses Enter.
//
// Errors:
//   - ErrInterrupt  when Ctrl-C is pressed.
//   - ErrEOF        when Ctrl-D is pressed on an empty input.
//   - ErrNotTerminal if the input is not a terminal.
//   - Any OS-level read error.
func (inp *Input) Read() (string, error) {
	restore, err := rawMode(inp.in)
	if err != nil {
		return "", err
	}
	defer restore()

	w := bufio.NewWriter(inp.out)

	buf := []rune(inp.defaultVal)
	if cap(buf) < inp.maxLen {
		tmp := make([]rune, len(buf), inp.maxLen)
		copy(tmp, buf)
		buf = tmp
	}
	cursor := len(buf)

	kr := newKeyReader(inp.in)
	defer kr.close()
	inp.cols = kr.cols
	inp.redraw(w, buf, cursor)
	w.Flush()

	for {
		msg, event := kr.wait(nil)
		if event == eventResize {
			inp.cols = kr.cols
			inp.redraw(w, buf, cursor)
			w.Flush()
			continue
		}
		if msg.err != nil {
			return string(buf), msg.err
		}
		switch inp.handleKey(msg.data, &buf, &cursor, w) {
		case keyConfirm:
			if inp.showField {
				inp.redrawClean(w, buf)
			}
			fmt.Fprint(w, "\r\n")
			w.Flush()
			return string(buf), nil
		case keyInterrupt:
			fmt.Fprint(w, "\r\n")
			w.Flush()
			return "", ErrInterrupt
		case keyEOF:
			fmt.Fprint(w, "\r\n")
			w.Flush()
			return "", ErrEOF
		}
		w.Flush()
	}
}

// ReadString is a package-level convenience wrapper.
// It creates an Input with the given maximum length and calls Read.
func ReadString(maxLen int) (string, error) {
	return New(maxLen).Read()
}

// ClearScreen writes the ANSI clear-screen + cursor-home sequence to w,
// presenting a blank terminal. Typically called before Form.Read() to start
// on a clean screen. Pass os.Stdout for the default terminal output.
func ClearScreen(w io.Writer) {
	fmt.Fprint(w, "\033[2J\033[H")
}

// ── internal helpers ─────────────────────────────────────────────────────────

// accepts reports whether the validator allows inserting r into buf at cursor.
func (inp *Input) accepts(r rune, buf []rune, cursor int) bool {
	if inp.validator == nil {
		return true
	}
	if !inp.validator(r, buf) {
		return false
	}
	if cursor == len(buf) {
		return true
	}
	// The validator does not know the position of r, so check that the runes
	// after it, if valid until now, still are.
	after := make([]rune, 0, len(buf)+1)
	after = append(append(append(after, buf[:cursor]...), r), buf[cursor:]...)
	for i := cursor; i < len(buf); i++ {
		if inp.validator(buf[i], buf[:i]) && !inp.validator(buf[i], after[:i+1]) {
			return false
		}
	}
	return true
}

// bufWidth returns the number of columns that buf occupies in the field.
func (inp *Input) bufWidth(buf []rune) int {
	if inp.mask != 0 {
		return len(buf) * runeWidth(inp.mask)
	}
	return textWidth(string(buf))
}

// visibleLimit returns the number of columns available for the text, or 0 if
// there is no limit. One column is reserved for the cursor after the text,
// which is on the closing bracket if there is one.
func (inp *Input) visibleLimit() int {
	if inp.cols <= 0 {
		return inp.width
	}
	room := inp.cols - inp.marginLeft - textWidth(inp.prompt) - inp.bracketOffset() - 1
	after := textWidth(inp.hint)
	if inp.note != "" {
		after += 2 + textWidth(inp.note)
	}
	if after > 0 {
		room = max(room-after, min(room, 10)) // the text is more important
	}
	if inp.width > 0 {
		room = min(room, inp.width)
	}
	return max(room, 1)
}

// fieldWidth returns the width of the empty field.
func (inp *Input) fieldWidth() int {
	if inp.width > 0 {
		return inp.width
	}
	return inp.maxLen
}

// window returns the part of buf to show, buf[start:end], which includes the
// cursor. It is all of buf unless the field or the terminal is too narrow.
func (inp *Input) window(buf []rune, cursor int) (start, end int) {
	limit := inp.visibleLimit()
	if limit == 0 || inp.bufWidth(buf) <= limit {
		return 0, len(buf)
	}
	for inp.bufWidth(buf[start:cursor]) > limit {
		start++
	}
	end = cursor
	for end < len(buf) && inp.bufWidth(buf[start:end+1]) <= limit {
		end++
	}
	return start, end
}

// cursorMoved updates the screen after a change of the cursor position only.
func (inp *Input) cursorMoved(w io.Writer, buf []rune, cursor int) {
	if start, end := inp.window(buf, cursor); end-start < len(buf) {
		inp.redraw(w, buf, cursor) // another part of the text may be visible
		return
	}
	inp.moveCursor(w, buf, cursor)
}

// bracketOffset returns 1 when brackets are enabled (accounts for the leading '[').
func (inp *Input) bracketOffset() int {
	if inp.showBrackets {
		return 1
	}
	return 0
}

// redrawClean redraws the field showing only the prompt and entered text,
// without placeholder characters or bracket delimiters.
// Used on confirmation to remove UI chrome before the final newline.
func (inp *Input) redrawClean(w io.Writer, buf []rune) {
	fmt.Fprint(w, "\r\033[K")
	if inp.marginLeft > 0 {
		fmt.Fprintf(w, "\033[%dC", inp.marginLeft)
	}
	colorWrap(w, inp.promptColor, inp.prompt)
	if inp.inputColor != "" {
		fmt.Fprint(w, string(inp.inputColor))
	}
	if inp.mask != 0 {
		for range buf {
			fmt.Fprintf(w, "%c", inp.mask)
		}
	} else {
		fmt.Fprint(w, string(buf))
	}
	if inp.inputColor != "" {
		fmt.Fprint(w, colorReset)
	}
}

// redraw repaints the full input line and repositions the cursor at `cursor`.
func (inp *Input) redraw(w io.Writer, buf []rune, cursor int) {
	// Erase first, because the previous text may have been wider. Erasing at the
	// end would remove the last character of a field that ends at the margin.
	fmt.Fprint(w, "\r\033[K", noWrap)
	if inp.marginLeft > 0 {
		fmt.Fprintf(w, "\033[%dC", inp.marginLeft)
	}
	colorWrap(w, inp.promptColor, inp.prompt)
	if inp.inputColor != "" {
		fmt.Fprint(w, string(inp.inputColor))
	}
	if inp.showBrackets {
		fmt.Fprint(w, "[")
	}
	start, end := inp.window(buf, cursor)
	visible := buf[start:end]
	if inp.mask != 0 {
		for range visible {
			fmt.Fprintf(w, "%c", inp.mask)
		}
	} else {
		fmt.Fprint(w, string(visible))
	}
	if inp.showField {
		// Fill up to maxLen columns. Wide characters use up the fill faster, and
		// the field only grows when the text itself is wider than that.
		width := inp.fieldWidth()
		if limit := inp.visibleLimit(); limit > 0 {
			width = min(width, limit)
		}
		remaining := width - inp.bufWidth(visible)
		if remaining > 0 {
			if inp.placeholder == 0 {
				// Default: continuous underline on spaces.
				fmt.Fprintf(w, "\033[4m%s\033[24m", strings.Repeat(" ", remaining))
			} else {
				pw := max(runeWidth(inp.placeholder), 1)
				fmt.Fprint(w, strings.Repeat(string(inp.placeholder), remaining/pw), strings.Repeat(" ", remaining%pw))
			}
		}
		if inp.showBrackets {
			fmt.Fprint(w, "]")
		}
	}
	if inp.inputColor != "" {
		fmt.Fprint(w, colorReset)
	}
	if inp.hint != "" {
		colorWrap(w, "\033[2m", inp.hint)
	}
	if inp.note != "" {
		fmt.Fprint(w, "  ", inp.note)
	}
	fmt.Fprint(w, wrap)
	inp.moveCursor(w, buf, cursor)
}

// moveCursor positions the terminal cursor on the rune of buf at index cursor.
func (inp *Input) moveCursor(w io.Writer, buf []rune, cursor int) {
	fmt.Fprint(w, "\r")
	start, _ := inp.window(buf, cursor)
	total := inp.marginLeft + textWidth(inp.prompt) + inp.bracketOffset() + inp.bufWidth(buf[start:cursor])
	if total > 0 {
		fmt.Fprintf(w, "\033[%dC", total)
	}
}
