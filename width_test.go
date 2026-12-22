package ginput

import (
	"bufio"
	"bytes"
	"testing"
)

func TestTextWidth(t *testing.T) {
	for s, want := range map[string]int{
		"":                   0,
		"abc":                3,
		"àçñ€·│═→":           8,
		"你好":                 4,
		"ひらカナ":               8,
		"한국어":                6,
		"ﾊﾝｶｸ":               4, // half-width katakana
		"ＡＢ":                 4, // full-width Latin
		"😀🚀":                 4,
		"e\u0301":            1, // e + combining acute
		"\u200bx":            1, // zero-width space
		"\u1112\u1161\u11ab": 2, // decomposed Hangul syllable
		"\u00ad":             1, // soft hyphen
	} {
		if got := textWidth(s); got != want {
			t.Errorf("textWidth(%q) = %d, want %d", s, got, want)
		}
	}
}

func TestCutToWidth(t *testing.T) {
	for _, c := range []struct {
		s    string
		cols int
		want string
	}{
		{"hello", 3, "hel"},
		{"hello", 9, "hello"},
		{"你好吗", 4, "你好"},
		{"你好吗", 5, "你好"}, // never half a character
		{"e\u0301x", 1, "e\u0301"},
		{"abc", 0, ""},
		{"abc", -2, ""},
	} {
		if got := cutToWidth(c.s, c.cols); got != c.want {
			t.Errorf("cutToWidth(%q, %d) = %q, want %q", c.s, c.cols, got, c.want)
		}
	}
}

// TestWideEditing checks the row and the cursor column after every key.
func TestWideEditing(t *testing.T) {
	const left, right, home, end, del = "\x1b[D", "\x1b[C", "\x1b[H", "\x1b[F", "\x1b[3~"
	type step struct {
		key, row string
		col      int
	}
	for name, c := range map[string]struct {
		inp   *Input
		steps []step
	}{
		"brackets, wide prompt": {New(6).WithPrompt("名: ").WithBrackets().WithPlaceholder('_'), []step{
			{"你", "名: [你____]", 7},
			{"a", "名: [你a___]", 8},
			{"😀", "名: [你a😀_]", 10},
			{left, "名: [你a😀_]", 8},
			{left, "名: [你a😀_]", 7},
			{left, "名: [你a😀_]", 5},
			{left, "名: [你a😀_]", 5},
			{right, "名: [你a😀_]", 7},
			{"好", "名: [你好a😀]", 9}, // wider than maxLen: the field grows
			{home, "名: [你好a😀]", 5},
			{end, "名: [你好a😀]", 12},
			{home, "名: [你好a😀]", 5},
			{del, "名: [好a😀_]", 5}, // and shrinks without leftovers
			{"\x05", "名: [好a😀_]", 10},
			{"\x7f", "名: [好a___]", 8},
			{"\x01", "名: [好a___]", 5},
			{"\x15", "名: [______]", 5},
		}},
		"only wide, up to the limit": {New(3).WithBrackets().WithPlaceholder('_'), []step{
			{"你", "[你_]", 3},
			{"你", "[你你]", 5},
			{"你", "[你你你]", 7},
			{"你", "[你你你]", 7}, // maxLen counts characters
			{"\x7f", "[你你]", 5},
			{"\x7f", "[你_]", 3},
		}},
		"mask": {New(4).WithMask('*').WithPlaceholder('_'), []step{
			{"你", "*___", 1},
			{"好", "**__", 2},
			{left, "**__", 1},
		}},
		"wide mask and placeholder": {New(5).WithMask('＊').WithPlaceholder('＿'), []step{
			{"a", "＊＿", 2},
			{"b", "＊＊", 4},
			{"c", "＊＊＊", 6},
		}},
		"combining mark": {New(5).WithPlaceholder('_'), []step{
			{"e", "e____", 1},
			{"\u0301", "e____", 1},
			{"x", "ex___", 2},
		}},
	} {
		var out bytes.Buffer
		w := bufio.NewWriter(&out)
		screen := &vt{rows: make([][]rune, 1)}
		var buf []rune
		cursor := 0
		c.inp.redraw(w, buf, cursor)
		for i, s := range c.steps {
			c.inp.handleKey([]byte(s.key), &buf, &cursor, w)
			w.Flush()
			screen.write(t, out.String())
			out.Reset()
			if got := rowText(screen.rows[0]); got != s.row || screen.col != s.col {
				t.Errorf("%s, step %d (%q): %q cursor %d; want %q cursor %d", name, i, s.key, got, screen.col, s.row, s.col)
			}
		}
	}
}

func TestNumericWidePromptCursor(t *testing.T) {
	var out bytes.Buffer
	w := bufio.NewWriter(&out)
	n := NewNumeric(3, 0).WithPrompt("数量: ").WithBrackets()
	n.render(w, numValue{abs: 42})
	w.Flush()
	screen := &vt{rows: make([][]rune, 1)}
	screen.write(t, out.String())
	if got := rowText(screen.rows[0]); got != "数量: [ 42]" || screen.col != 10 {
		t.Errorf("got %q cursor %d, want %q cursor 10", got, screen.col, "数量: [ 42]")
	}
}

// A field wider than the terminal stays on one row and scrolls horizontally.
func TestNarrowTerminalEditing(t *testing.T) {
	const left, home, end = "\x1b[D", "\x1b[H", "\x1b[F"
	type step struct {
		key, row string
		col      int
	}
	for name, c := range map[string]struct {
		inp   *Input
		steps []step
	}{
		"brackets": {New(20).WithPrompt("P: ").WithBrackets().WithPlaceholder('_'), []step{ // 5 columns for text
			{"abcd", "P: [abcd_]", 8},
			{"e", "P: [abcde]", 9},
			{"f", "P: [bcdef]", 9},
			{"g", "P: [cdefg]", 9},
			{left, "P: [bcdef]", 9},
			{home, "P: [abcde]", 4},
			{"X", "P: [Xabcd]", 5},
			{end, "P: [cdefg]", 9},
			{"\x7f", "P: [bcdef]", 9},
			{"\x15", "P: [_____]", 4},
		}},
		"plain, wide characters": {New(20).WithPrompt("P: ").WithPlaceholder('_'), []step{ // 6 columns
			{"你好吗", "P: 你好吗", 9},
			{"a", "P: 好吗a_", 8},
			{home, "P: 你好吗", 3},
		}},
		"prompt wider than the terminal": {New(5).WithPrompt("long prompt: "), []step{
			{"a", "long promp", 9},
		}},
	} {
		var out bytes.Buffer
		w := bufio.NewWriter(&out)
		screen := newVT(3)
		screen.cols, c.inp.cols = 10, 10
		var buf []rune
		cursor := 0
		c.inp.redraw(w, buf, cursor)
		for i, s := range c.steps {
			for _, key := range splitKeys(s.key) {
				c.inp.handleKey(key, &buf, &cursor, w)
			}
			w.Flush()
			screen.write(t, out.String())
			out.Reset()
			got := nonBlank(screen.rows)
			if name == "prompt wider than the terminal" { // the last column is overwritten
				got[0] = got[0][:9] + "p"
			}
			if len(got) != 1 || got[0] != s.row || screen.col != s.col {
				t.Errorf("%s, step %d (%q): %q cursor %d; want %q cursor %d", name, i, s.key, got, screen.col, s.row, s.col)
			}
		}
	}
}

func splitKeys(s string) (keys [][]byte) {
	b := []byte(s)
	for n := keyLen(b); n > 0; n = keyLen(b) {
		keys = append(keys, b[:n])
		b = b[n:]
	}
	return keys
}
