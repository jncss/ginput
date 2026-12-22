package ginput

import (
	"strings"
	"testing"
)

// wideTail marks the second cell of a double-width character.
const wideTail = -1

// vt replays terminal output on a small screen, supporting only the control
// sequences used by this package.
type vt struct {
	rows     [][]rune
	row, col int
	history  [][]rune // rows scrolled out of the screen
	cols     int      // width; 0 = unlimited
	noWrap   bool     // text beyond the last column overwrites it
	resized  bool     // since the last erase: the cursor may hit the top
}

// newVT returns a screen of the given height with the cursor on the last row,
// as after running commands in a terminal for a while.
func newVT(height int) *vt { return &vt{rows: make([][]rune, height), row: height - 1, cols: 80} }

func (v *vt) lineFeed() {
	if v.row++; v.row == len(v.rows) { // scroll
		v.history = append(v.history, v.rows[0])
		v.rows = append(v.rows[1:], nil)
		v.row--
	}
}

// resizeStyle is how a terminal reacts to a new size; it is not standardised.
type resizeStyle struct {
	reflow bool // split the lines that do not fit, instead of cutting them
	pull   bool // when growing, bring back rows from the history
}

func (v *vt) resize(rows, cols int, style resizeStyle) {
	v.resized = true
	if cols < v.cols {
		var out [][]rune
		row, col := v.row, v.col
		for i, r := range v.rows {
			if i == v.row {
				row = len(out)
			}
			if style.reflow {
				if i == v.row {
					row, col = row+v.col/cols, v.col%cols
				}
				for len(r) > cols {
					out = append(out, r[:cols:cols])
					r = r[cols:]
				}
			}
			out = append(out, r[:min(len(r), cols):min(len(r), cols)])
		}
		v.rows, v.row, v.col = out, row, min(col, cols-1)
		for len(v.rows) <= v.row {
			v.rows = append(v.rows, nil)
		}
	}
	v.cols = cols
	for len(v.rows) > rows {
		if last := len(v.rows) - 1; v.row < last {
			v.rows = v.rows[:last]
		} else {
			v.history = append(v.history, v.rows[0])
			v.rows = v.rows[1:]
			v.row--
		}
	}
	for len(v.rows) < rows {
		if n := len(v.history); style.pull && n > 0 {
			v.rows = append([][]rune{v.history[n-1]}, v.rows...)
			v.history = v.history[:n-1]
			v.row++
		} else {
			v.rows = append(v.rows, nil)
		}
	}
}

func (v *vt) write(t *testing.T, out string) {
	t.Helper()
	rs := []rune(out)
	for i := 0; i < len(rs); i++ {
		switch r := rs[i]; r {
		case '\r':
			v.col = 0
		case '\n':
			v.lineFeed()
		case byteEsc:
			i += 2            // ESC [
			if rs[i] == '?' { // ESC [ ? 7 l, ESC [ ? 7 h
				if rs[i+1] != '7' {
					t.Fatalf("unsupported mode %c", rs[i+1])
				}
				i += 2
				v.noWrap = rs[i] == 'l'
				continue
			}
			if v.cols > 0 && v.col >= v.cols && rs[i] != 'm' {
				v.col = v.cols - 1 // the cursor is still on the last column
			}
			n, digits := 0, false
			for ; rs[i] >= '0' && rs[i] <= '9'; i++ {
				n, digits = n*10+int(rs[i]-'0'), true
			}
			if !digits {
				n = 1
			}
			switch rs[i] {
			case 'A':
				if v.row -= n; v.row < 0 && v.resized {
					v.row = 0
				} else if v.row < 0 {
					t.Fatalf("cursor moved %d rows above the screen", -v.row)
				}
			case 'B':
				if v.row += n; v.row >= len(v.rows) {
					t.Fatalf("cursor moved %d rows below the screen", v.row-len(v.rows)+1)
				}
			case 'C':
				v.col += n
				if v.cols > 0 {
					v.col = min(v.col, v.cols-1)
				}
			case 'H':
				v.row, v.col = 0, 0
			case 'K':
				if digits { // ESC [ 2 K
					v.rows[v.row] = nil
				} else if v.col < len(v.rows[v.row]) {
					v.rows[v.row] = v.rows[v.row][:v.col]
				}
			case 'J':
				v.resized = false
				v.rows[v.row] = v.rows[v.row][:min(v.col, len(v.rows[v.row]))]
				for i := v.row + 1; i < len(v.rows); i++ {
					v.rows[i] = nil
				}
			case 'm':
			default:
				t.Fatalf("unsupported sequence ESC [ %d %c", n, rs[i])
			}
		default:
			// Deliberately independent of runeWidth: just the ranges used in tests.
			width := 1
			switch {
			case r >= 0x300 && r <= 0x36f:
				continue // combining mark: drawn over the previous cell
			case r >= 0x2e80 && r <= 0xff60, r >= 0x1f300:
				width = 2
			}
			if v.cols > 0 && v.col+width > v.cols {
				if v.noWrap {
					v.col = v.cols - width
				} else {
					v.col = 0
					v.lineFeed()
				}
			}
			for len(v.rows[v.row]) < v.col+width {
				v.rows[v.row] = append(v.rows[v.row], ' ')
			}
			v.rows[v.row][v.col] = r
			if width == 2 {
				v.rows[v.row][v.col+1] = wideTail
			}
			v.col += width
		}
	}
}

// rowText returns the visible text of a row, without trailing spaces.
func rowText(row []rune) string {
	var sb strings.Builder
	for _, r := range row {
		if r != wideTail {
			sb.WriteRune(r)
		}
	}
	return strings.TrimRight(sb.String(), " ")
}

// nonBlank returns the text of the rows that are not blank.
func nonBlank(rows [][]rune) []string {
	var texts []string
	for _, r := range rows {
		if s := rowText(r); s != "" {
			texts = append(texts, s)
		}
	}
	return texts
}

// checkScreen replays out on a terminal of the given height, starting on its
// last row, and compares the result without blank lines and trailing spaces.
func checkScreen(t *testing.T, out string, height int, want ...string) {
	t.Helper()
	v := newVT(height)
	v.write(t, out)
	got := nonBlank(v.rows)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("screen:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
