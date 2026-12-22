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
}

// newVT returns a screen of the given height with the cursor on the last row,
// as after running commands in a terminal for a while.
func newVT(height int) *vt { return &vt{rows: make([][]rune, height), row: height - 1} }

func (v *vt) write(t *testing.T, out string) {
	t.Helper()
	rs := []rune(out)
	for i := 0; i < len(rs); i++ {
		switch r := rs[i]; r {
		case '\r':
			v.col = 0
		case '\n':
			if v.row++; v.row == len(v.rows) { // scroll
				v.history = append(v.history, v.rows[0])
				v.rows = append(v.rows[1:], nil)
				v.row--
			}
		case byteEsc:
			i += 2 // ESC [
			n, digits := 0, false
			for ; rs[i] >= '0' && rs[i] <= '9'; i++ {
				n, digits = n*10+int(rs[i]-'0'), true
			}
			if !digits {
				n = 1
			}
			switch rs[i] {
			case 'A':
				if v.row -= n; v.row < 0 {
					t.Fatalf("cursor moved %d rows above the screen", -v.row)
				}
			case 'B':
				if v.row += n; v.row >= len(v.rows) {
					t.Fatalf("cursor moved %d rows below the screen", v.row-len(v.rows)+1)
				}
			case 'C':
				v.col += n
			case 'K':
				if digits { // ESC [ 2 K
					v.rows[v.row] = nil
				} else if v.col < len(v.rows[v.row]) {
					v.rows[v.row] = v.rows[v.row][:v.col]
				}
			case 'J':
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
