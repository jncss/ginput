// Package ginput – fieldView: scrolling of forms taller than the terminal.
package ginput

import (
	"bufio"
	"fmt"

	"golang.org/x/term"
)

// fieldView is the part of a form's entries shown on screen. When all of them
// fit it is simply the whole list; otherwise it shows height entries starting
// at top, between two rows that tell how many are hidden above and below.
type fieldView struct {
	top    int  // first visible entry
	height int  // number of visible entries
	marks  bool // the two rows with the hidden counts are shown
	scroll bool // not all entries fit
}

// newFieldView returns a view of n entries that uses at most maxRows rows.
func newFieldView(n, maxRows int) fieldView {
	if n <= maxRows {
		return fieldView{height: n}
	}
	if maxRows < 4 { // too small to spend two rows on the counts
		return fieldView{height: max(maxRows, 1), scroll: true}
	}
	return fieldView{height: maxRows - 2, marks: true, scroll: true}
}

// rows returns the number of terminal rows of the view.
func (v fieldView) rows() int {
	if v.marks {
		return v.height + 2
	}
	return v.height
}

// row returns the row of entry i, relative to the first row of the view.
func (v fieldView) row(i int) int {
	if v.marks {
		return i - v.top + 1
	}
	return i - v.top
}

// fieldRowLimit returns how many rows can be used for entries on a terminal
// with termRows rows (0 = unknown, no limit). headerRows is the height of the
// header, which is only drawn once and may scroll out of the screen if there
// would be too little space for the entries; otherRows is the height of
// everything else.
func fieldRowLimit(entries, termRows, headerRows, otherRows int) int {
	const comfortable = 5
	if termRows <= 0 {
		return entries
	}
	limit := termRows - otherRows - headerRows
	if limit < min(entries, comfortable) {
		limit = termRows - otherRows
	}
	return max(limit, 1)
}

// termRowsOrZero returns the row count of the terminal identified by fd, or 0
// if it cannot be determined.
func termRowsOrZero(fd int) int {
	_, rows, err := term.GetSize(fd)
	if err != nil || rows <= 0 {
		return 0
	}
	return rows
}

// moveRows moves the terminal cursor n rows down, or up if n is negative.
func moveRows(w *bufio.Writer, n int) {
	if n > 0 {
		fmt.Fprintf(w, "\033[%dB", n)
	} else if n < 0 {
		fmt.Fprintf(w, "\033[%dA", -n)
	}
}

// scrollTo makes entry i visible and reports whether the view moved. It also
// tries to show the labels and separators right above the entry, and those
// after the last field.
func (f *Form) scrollTo(i int) bool {
	v := &f.view
	if !v.scroll {
		return false
	}
	first, last := i, i
	if f.entries[i].interactive {
		for first > 0 && !f.entries[first-1].interactive {
			first--
		}
		if i == f.lastActive() {
			last = len(f.entries) - 1
		}
	}
	old := v.top
	if last >= v.top+v.height {
		v.top = last - v.height + 1
	}
	if first < v.top {
		v.top = first
	}
	// The entry itself comes first if there is no space for everything.
	if i >= v.top+v.height {
		v.top = i - v.height + 1
	}
	return v.top != old
}

// drawFields draws all rows of the view, starting on the cursor row, and
// leaves the cursor on the row below it.
func (f *Form) drawFields(w *bufio.Writer) {
	v := f.view
	if v.marks {
		f.drawHidden(w, "↑", v.top)
	}
	for _, e := range f.entries[v.top : v.top+v.height] {
		fmt.Fprint(w, "\r\033[K")
		e.field.fieldRender(w)
		fmt.Fprint(w, "\r\n")
	}
	if v.marks {
		f.drawHidden(w, "↓", len(f.entries)-v.top-v.height)
	}
}

// drawHidden draws a row with the number of entries hidden in one direction,
// or a blank row if there are none.
func (f *Form) drawHidden(w *bufio.Writer, arrow string, count int) {
	fmt.Fprint(w, "\r\033[K")
	if count > 0 {
		if f.marksOffsetX > 0 {
			fmt.Fprintf(w, "\033[%dC", f.marksOffsetX)
		}
		colorWrap(w, "\033[2m", fmt.Sprintf("%s %d", arrow, count))
	}
	fmt.Fprint(w, "\r\n")
}

// drawAllClean replaces everything from the first row of the view, where the
// cursor must be, to the end of the screen with all entries in their final
// form. The terminal scrolls as needed.
func (f *Form) drawAllClean(w *bufio.Writer) {
	fmt.Fprint(w, "\r\033[J")
	for _, e := range f.entries {
		e.field.fieldRenderClean(w)
		fmt.Fprint(w, "\r\n")
	}
}
