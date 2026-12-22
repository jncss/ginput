// Package ginput – listBox: the drop-down list of SelectInput, MultiSelectInput and FileInput.
package ginput

import (
	"bufio"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// defaultListRows is the number of options shown by WithList(0).
const defaultListRows = 10

// listField is a field that can open a list.
type listField interface {
	formField
	// openBox returns the list to show.
	openBox() *listBox
	// boxKey processes a key that is special in the list of this field, and
	// reports whether it was.
	boxKey(b *listBox, key []byte) bool
	// choose updates the field with the selected option, and reports whether the
	// list has to be closed. result is keyConfirm, keyNext or keyPrev.
	choose(b *listBox, result keyResult) bool
}

// listBox is an open list. Its first row takes the place of the field and shows
// the filter that the user types; the options that match it are below:
//
//	Country: < an      > 1/2
//	         > Andorra
//	           France
type listBox struct {
	// drawFirst draws the first row, and returns the column of the cursor, after
	// the filter, and the width of the row.
	drawFirst  func(w *bufio.Writer, filter, counter string, cols int) (column, width int)
	indent     int   // column of the options
	inputColor Color // of the options
	maxRows    int   // wanted height
	maxFilter  int   // columns; -1 = no limit
	free       bool  // Enter and Tab are also valid when nothing matches

	labels  []string
	marks   []bool   // options marked with [x]; nil = without marks
	hidden  []bool   // options shown only if the filter starts with a dot; can be nil
	initial int      // option selected without a filter
	folded  []string // labels as compared with the filter
	width   int      // of the widest label
	note    string   // shown instead of the counter until the next key

	filter  []rune
	matches []int // indexes of the options that match the filter
	current int   // selected match
	top     int   // first visible match
	height  int   // rows for options; the same for any filter
	drawn   int   // width of what is on the screen
}

// setOptions replaces the options and clears the filter.
func (b *listBox) setOptions(labels []string, hidden []bool, initial int) {
	b.labels, b.hidden, b.initial = labels, hidden, initial
	b.folded, b.width = nil, 0
	for _, label := range labels {
		b.folded = append(b.folded, foldText(label))
		b.width = max(b.width, textWidth(label))
	}
	b.filter = nil
	b.update()
}

// selected returns the index of the selected option, or -1 if none matches.
func (b *listBox) selected() int {
	if len(b.matches) == 0 {
		return -1
	}
	return b.matches[b.current]
}

// update applies the filter. It selects the first option that starts with it,
// or else the first one that contains it.
func (b *listBox) update() {
	b.matches, b.current = b.matches[:0], 0
	filter := foldText(string(b.filter))
	found := false
	for i, label := range b.folded {
		if !strings.Contains(label, filter) || b.hidden != nil && b.hidden[i] && !strings.HasPrefix(filter, ".") {
			continue
		}
		best := strings.HasPrefix(label, filter)
		if len(b.filter) == 0 {
			best = i == b.initial
		}
		if best && !found {
			b.current, found = len(b.matches), true
		}
		b.matches = append(b.matches, i)
	}
	b.top = b.current - b.height/2 // with some context; draw corrects it
}

func (b *listBox) move(delta int) {
	b.current = max(0, min(b.current+delta, len(b.matches)-1))
}

// typeRune adds r to the filter.
func (b *listBox) typeRune(r rune) {
	filter := append(b.filter[:len(b.filter):len(b.filter)], r)
	if r == ' ' && len(b.filter) == 0 || b.maxFilter >= 0 && textWidth(string(filter)) > b.maxFilter {
		return
	}
	b.filter = filter
	b.update()
}

// key processes a key. If it closes the list, done is true and result is
// keyConfirm, keyNext or keyPrev to choose the selected option, keyNone to
// cancel, or keyInterrupt.
func (b *listBox) key(data []byte) (result keyResult, done bool) {
	result = keyNone
	switch string(data) {
	case "\x1b":
		return keyNone, true
	case "\x03":
		return keyInterrupt, true
	case "\r", "\n":
		result = keyConfirm
	case "\t":
		result = keyNext
	case "\x1b[Z":
		result = keyPrev
	case "\x1b[A":
		if b.current--; b.current < 0 {
			b.move(len(b.matches))
		}
	case "\x1b[B":
		if b.current++; b.current >= len(b.matches) {
			b.current = 0
		}
	case "\x1b[5~":
		b.move(-b.height)
	case "\x1b[6~":
		b.move(b.height)
	case "\x1b[H", "\x1b[1~":
		b.move(-len(b.matches))
	case "\x1b[F", "\x1b[4~":
		b.move(len(b.matches))
	case "\x7f", "\b":
		if n := len(b.filter); n > 0 {
			b.filter = b.filter[:n-1]
			b.update()
		}
	case "\x15": // Ctrl-U
		b.filter = nil
		b.update()
	default:
		if r, size := utf8.DecodeRune(data); size == len(data) && unicode.IsPrint(r) {
			b.typeRune(r)
		}
	}
	// Without matches there is nothing to choose: the list stays open.
	return result, result != keyNone && (len(b.matches) > 0 || b.free)
}

// draw draws the list starting on the cursor row, and leaves the cursor there,
// after the filter. cols is the width of the terminal (0 = unknown).
func (b *listBox) draw(w *bufio.Writer, cols int) {
	b.top = min(b.top, b.current, len(b.matches)-b.height)
	b.top = max(b.top, b.current-b.height+1, 0)

	position := 0
	if len(b.matches) > 0 {
		position = b.current + 1
	}
	counter := fmt.Sprintf(" %d/%d", position, len(b.matches))
	if b.note != "" {
		counter = " " + b.note
	}
	labelWidth := b.width
	if b.marks != nil {
		labelWidth += len("[x] ")
		marked := 0
		for _, m := range b.marks {
			if m {
				marked++
			}
		}
		counter += fmt.Sprintf("  [x] %d", marked)
	}
	column, drawn := b.drawFirst(w, string(b.filter), counter, cols)
	indent, width := b.indent, labelWidth
	if cols > 0 { // a long prompt must not hide the options
		width = min(width, max(cols-2, 1))
		indent = max(0, min(indent, cols-width-2))
	}
	b.drawn = max(drawn, indent+2+width)
	fmt.Fprint(w, noWrap)
	for i := b.top; i < b.top+b.height; i++ {
		fmt.Fprint(w, "\r\n\033[K")
		if i >= len(b.matches) {
			continue
		}
		if indent > 0 {
			fmt.Fprintf(w, "\033[%dC", indent)
		}
		label := b.labels[b.matches[i]]
		if b.marks != nil && b.marks[b.matches[i]] {
			label = "[x] " + label
		} else if b.marks != nil {
			label = "[ ] " + label
		}
		label = cutToWidth(label, width)
		label += strings.Repeat(" ", width-textWidth(label))
		if i == b.current {
			colorWrap(w, b.inputColor, "\033[7m> "+label+"\033[27m")
		} else {
			colorWrap(w, b.inputColor, "  "+label)
		}
	}
	fmt.Fprint(w, wrap)
	moveRows(w, -b.height)
	fmt.Fprint(w, "\r")
	if column > 0 {
		fmt.Fprintf(w, "\033[%dC", column)
	}
}

// listHost is what surrounds the field whose list is opened. Rows are counted
// from the first one that the list can cover.
type listHost struct {
	row     func() int // row of the field
	headers int        // rows above row 0
	needed  int        // those of them that must not scroll out of the screen
	redraw  func()     // draw all from row 0, where the cursor is, and go to the field
	// resize does the same for a new terminal size, with the cursor on row and
	// an open list of the given width.
	resize func(row, width int)
}

// soloHost returns the listHost of a field without a form. render draws it for
// the current terminal size, and cols is the size for which it was drawn.
func soloHost(w *bufio.Writer, kr *keyReader, f formField, cols *int, render func()) listHost {
	return listHost{
		row:    func() int { return 0 },
		redraw: render,
		resize: func(_, width int) {
			eraseForResize(w, kr.cols >= *cols || max(width, f.drawnWidth()) <= kr.cols, 0, 0)
			*cols = kr.cols
			render()
		},
	}
}

// placeList returns the row where a list of want options starts, and how many
// of them can be shown. The list starts on the row of the field, or above it if
// there is not enough space below.
func placeList(row, termRows, headers, needed, want int) (start, height int) {
	const comfortable = 5
	if termRows <= 0 { // unknown
		return row, want
	}
	for _, above := range []int{headers, needed} {
		free := termRows - above - 1
		height = min(want, free)
		start = min(row, free-height)
		if height >= min(want, comfortable) {
			break
		}
	}
	return start, max(height, 1)
}

// openList shows the list of f until the user closes it, and updates f if an
// option is chosen. key is the key that opened it, if any. The cursor must be on the
// field and ends there. While it is open, the list gets all keys. The result is
// like that of listBox.key.
func openList(w *bufio.Writer, kr *keyReader, f listField, key []byte, host listHost) (keyResult, error) {
	b := f.openBox()
	start := 0
	place := func() {
		row := host.row()
		start, b.height = placeList(row, kr.rows, host.headers, host.needed, b.maxRows)
		moveRows(w, start-row)
		fmt.Fprint(w, "\r\033[J")
		b.top = b.current - b.height/2
		b.draw(w, kr.cols)
		w.Flush()
	}
	if r, size := utf8.DecodeRune(key); size > 0 && unicode.IsPrint(r) {
		b.typeRune(r)
	}
	place()
	for {
		msg, event := kr.wait(nil)
		if event == eventResize {
			host.resize(start, b.drawn)
			place()
			continue
		}
		if msg.err != nil {
			return keyNone, msg.err
		}
		b.note = ""
		result, done := keyNone, false
		if !f.boxKey(b, msg.data) {
			result, done = b.key(msg.data)
		}
		if result == keyConfirm || result == keyNext || result == keyPrev {
			done = done && f.choose(b, result)
		}
		if !done {
			b.draw(w, kr.cols)
			w.Flush()
			continue
		}
		moveRows(w, -start)
		fmt.Fprint(w, "\r\033[J")
		host.redraw()
		w.Flush()
		return result, nil
	}
}

// openList opens the list of the active field.
func (f *Form) openList(w *bufio.Writer, kr *keyReader, active int, key []byte) (keyResult, error) {
	result, err := openList(w, kr, f.entries[active].field.(listField), key, listHost{
		row:     func() int { return f.view.row(active) },
		headers: headerLines(f.header),
		redraw:  func() { f.drawBody(w, active) },
		resize:  func(row, width int) { f.resizeFrom(w, row, width, active, kr.cols, kr.rows) },
	})
	return stayAfterEnter(result), err
}

// openList opens the list of the active field of page p.
func (mf *MultiForm) openList(w *bufio.Writer, kr *keyReader, p *Page, active int, key []byte) (keyResult, error) {
	result, err := openList(w, kr, p.form.entries[active].field.(listField), key, listHost{
		row:     func() int { return p.form.view.row(active) },
		headers: mf.globalHeaderLines() + mf.maxPHLines,
		needed:  mf.maxPHLines,
		redraw: func() {
			mf.drawFieldsArea(w, p)
			mf.drawFooter(w)
			moveRows(w, mf.fieldRow(p, active)-mf.totalRowsFixed())
			p.form.entries[active].field.fieldRender(w)
		},
		resize: func(row, width int) { mf.resizeFrom(w, p, row, width, active, kr.cols, kr.rows) },
	})
	return stayAfterEnter(result), err
}

// stayAfterEnter makes Enter in a list only close it, without leaving the field.
func stayAfterEnter(result keyResult) keyResult {
	if result == keyConfirm {
		return keyNone
	}
	return result
}

// foldText returns s in lower case and without accents, to compare it with what
// the user types.
func foldText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) || r == '·' { // combining marks; "col·legi"
			return -1
		}
		r = unicode.ToLower(r)
		if base, ok := baseLetters[r]; ok {
			return base
		}
		return r
	}, s)
}

// baseLetters maps the accented letters of European languages to plain ones.
var baseLetters = func() map[rune]rune {
	m := make(map[rune]rune)
	for _, group := range []string{
		"aàáâãäåāăą", "cçćĉċč", "dďđ", "eèéêëēĕėęě", "gĝğġģ", "hĥħ", "iìíîïĩīĭįı", "jĵ", "kķ", "lĺļľł",
		"nñńņň", "oòóôõöøōŏő", "rŕŗř", "sśŝşšș", "tţťŧț", "uùúûüũūŭůűų", "wŵ", "yýÿŷ", "zźżž",
	} {
		rs := []rune(group)
		for _, r := range rs[1:] {
			m[r] = rs[0]
		}
	}
	return m
}()
