package ginput

import (
	"strings"
	"testing"
)

// vt replays terminal output on a small screen, supporting only the control
// sequences used by this package.
type vt struct {
	rows     [][]rune
	row, col int
}

func (v *vt) write(t *testing.T, out string) {
	t.Helper()
	rs := []rune(out)
	for i := 0; i < len(rs); i++ {
		switch r := rs[i]; r {
		case '\r':
			v.col = 0
		case '\n':
			if v.row++; v.row == len(v.rows) { // scroll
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
				v.row = max(v.row-n, 0)
			case 'B':
				v.row = min(v.row+n, len(v.rows)-1)
			case 'C':
				v.col += n
			case 'K':
				if digits { // ESC [ 2 K
					v.rows[v.row] = nil
				} else if v.col < len(v.rows[v.row]) {
					v.rows[v.row] = v.rows[v.row][:v.col]
				}
			case 'm':
			default:
				t.Fatalf("unsupported sequence ESC [ %d %c", n, rs[i])
			}
		default:
			for len(v.rows[v.row]) <= v.col {
				v.rows[v.row] = append(v.rows[v.row], ' ')
			}
			v.rows[v.row][v.col] = r
			v.col++
		}
	}
}

// checkScreen replays out on a terminal of the given height, starting on its
// last row, and compares the result without blank lines and trailing spaces.
func checkScreen(t *testing.T, out string, height int, want ...string) {
	t.Helper()
	v := &vt{rows: make([][]rune, height), row: height - 1}
	v.write(t, out)
	var got []string
	for _, r := range v.rows {
		if s := strings.TrimRight(string(r), " "); s != "" {
			got = append(got, s)
		}
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("screen:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
