package ginput

import (
	"bufio"
	"bytes"
	"reflect"
	"strings"
	"testing"
)

// TestListKeys checks the rows, the cursor and the selected option after keys.
func TestListKeys(t *testing.T) {
	const up, down, pgUp, pgDn, home, end, back, clear = "\x1b[A", "\x1b[B", "\x1b[5~", "\x1b[6~", "\x1b[H", "\x1b[F", "\x7f", "\x15"
	s := NewSelect("Alger", "Àustria", "Itàlia", "Malta", "Txèquia", "Col·legi", "中文").WithPrompt("P: ").WithList(3)
	for _, c := range []struct {
		keys string
		col  int
		want []string
	}{
		{"", 5, []string{"P: <          > 1/7", "   > Alger", "     Àustria", "     Itàlia"}},
		{down + down + down, 5, []string{"P: <          > 4/7", "     Àustria", "     Itàlia", "   > Malta"}},
		{down + down + down + up, 5, []string{"P: <          > 3/7", "     Àustria", "   > Itàlia", "     Malta"}},
		{up, 5, []string{"P: <          > 7/7", "     Txèquia", "     Col·legi", "   > 中文"}},
		{up + down, 5, []string{"P: <          > 1/7", "   > Alger", "     Àustria", "     Itàlia"}},
		{pgDn, 5, []string{"P: <          > 4/7", "     Àustria", "     Itàlia", "   > Malta"}},
		{pgDn + pgDn + pgDn, 5, []string{"P: <          > 7/7", "     Txèquia", "     Col·legi", "   > 中文"}},
		{end + pgUp, 5, []string{"P: <          > 4/7", "   > Malta", "     Txèquia", "     Col·legi"}},
		{end + home, 5, []string{"P: <          > 1/7", "   > Alger", "     Àustria", "     Itàlia"}},
		// The filter ignores case and accents, and prefers what starts with it.
		{"a", 6, []string{"P: < a        > 1/5", "   > Alger", "     Àustria", "     Itàlia"}},
		{"ALIA", 9, []string{"P: < ALIA     > 1/1", "   > Itàlia"}},
		{"m", 6, []string{"P: < m        > 1/1", "   > Malta"}},
		{"t", 6, []string{"P: < t        > 4/4", "     Itàlia", "     Malta", "   > Txèquia"}},
		{"colle", 10, []string{"P: < colle    > 1/1", "   > Col·legi"}},
		{"e\u0300", 6, []string{"P: < e\u0300        > 1/3", "   > Alger", "     Txèquia", "     Col·legi"}},
		{"中", 7, []string{"P: < 中       > 1/1", "   > 中文"}},
		{"xy", 7, []string{"P: < xy       > 0/0"}},
		{"xy" + up + down + pgDn + end + home, 7, []string{"P: < xy       > 0/0"}},
		{"mx" + back, 6, []string{"P: < m        > 1/1", "   > Malta"}},
		{"mx" + clear, 5, []string{"P: <          > 1/7", "   > Alger", "     Àustria", "     Itàlia"}},
		{"  ma", 7, []string{"P: < ma       > 1/1", "   > Malta"}},
		{"aaaaaaaaaaaa", 13, []string{"P: < aaaaaaaa > 0/0"}},
		{"\x1ba\x01" + back, 5, []string{"P: <          > 1/7", "   > Alger", "     Àustria", "     Itàlia"}},
	} {
		b := newSelectBox(s, 0, s.labelWidth())
		b.height = 3
		b.update()
		var out bytes.Buffer
		w := bufio.NewWriter(&out)
		screen := newVT(4)
		screen.row = 0
		b.draw(w, 80)
		for keys := []byte(c.keys); len(keys) > 0; {
			n := keyLen(keys)
			if _, done := b.key(keys[:n]); done {
				t.Errorf("%q: closed", c.keys)
			}
			b.draw(w, 80)
			keys = keys[n:]
		}
		w.Flush()
		screen.write(t, out.String())
		want := append([]string(nil), c.want...)
		want[0] = strings.ReplaceAll(want[0], "\u0300", "") // vt does not keep marks
		if got := nonBlank(screen.rows); !reflect.DeepEqual(got, want) || screen.row != 0 || screen.col != c.col {
			t.Errorf("%q: cursor %d,%d\n%s\nwant 0,%d\n%s", c.keys, screen.row, screen.col, strings.Join(got, "\n"), c.col, strings.Join(want, "\n"))
		}
	}
}

func TestListClose(t *testing.T) {
	s := NewSelect("a", "b").WithList(0)
	for _, c := range []struct {
		filter, key string
		result      keyResult
		done        bool
	}{
		{"b", "\r", keyConfirm, true},
		{"b", "\t", keyNext, true},
		{"b", "\x1b[Z", keyPrev, true},
		{"b", "\x1b", keyNone, true},
		{"b", "\x03", keyInterrupt, true},
		{"x", "\x1b", keyNone, true},
		{"x", "\x03", keyInterrupt, true},
	} {
		b := newSelectBox(s, 0, s.labelWidth())
		b.typeRune([]rune(c.filter)[0])
		if result, done := b.key([]byte(c.key)); result != c.result || done != c.done {
			t.Errorf("%q, %q: got %v, %v", c.filter, c.key, result, done)
		}
	}
	for _, key := range []string{"\r", "\t", "\x1b[Z"} { // nothing to choose
		b := newSelectBox(s, 0, s.labelWidth())
		b.typeRune('x')
		if _, done := b.key([]byte(key)); done {
			t.Errorf("%q closed a list without matches", key)
		}
	}
}

func TestPlaceList(t *testing.T) {
	for termRows := 0; termRows < 30; termRows++ {
		for headers := 0; headers < 12; headers++ {
			for row := 0; row < 25; row++ {
				for want := 1; want < 15; want++ {
					needed := headers / 2
					start, height := placeList(row, termRows, headers, needed, want)
					if start < 0 || start > row || height < 1 || height > want {
						t.Fatalf("%d %d %d %d: got %d, %d", row, termRows, headers, want, start, height)
					}
					if termRows == 0 {
						continue
					}
					if used := needed + start + 1 + height; used > termRows && termRows > needed+1 {
						t.Fatalf("%d %d %d %d: %d rows used", row, termRows, headers, want, used)
					}
					if start < row && headers+row+1+height <= termRows {
						t.Fatalf("%d %d %d %d: start %d without need", row, termRows, headers, want, start)
					}
				}
			}
		}
	}
}

func TestListFromJSON(t *testing.T) {
	f, err := NewFormFromJSON([]byte(`{"fields": [
		{"key": "a", "type": "select", "options": ["x", "y"], "listRows": 7},
		{"key": "b", "type": "select", "options": ["x", "y"]}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []int{7, 0} {
		if got := f.entries[i].field.(*selectField).s.listRows; got != want {
			t.Errorf("field %d: listRows %d, want %d", i, got, want)
		}
	}
}
