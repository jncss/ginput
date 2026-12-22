package ginput

import (
	"reflect"
	"testing"
)

func TestKeyLenSplitsInput(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
		rest string // incomplete key left waiting for more input
	}{
		{"", nil, ""},
		{"ab\r", []string{"a", "b", "\r"}, ""},
		{"é€😀", []string{"é", "€", "😀"}, ""},
		{"a\xe2\x82", []string{"a"}, "\xe2\x82"},
		{"\xe2a", []string{"\xe2", "a"}, ""},
		{"\x1b[A\x1b[Bx", []string{"\x1b[A", "\x1b[B", "x"}, ""},
		{"\x1b[6~\x1b[15~\x1b[1;5C", []string{"\x1b[6~", "\x1b[15~", "\x1b[1;5C"}, ""},
		{"\x1bOPa", []string{"\x1bOP", "a"}, ""},
		{"\x1b[[Aa", []string{"\x1b[[A", "a"}, ""},
		{"\x1b[3", nil, "\x1b[3"},
		{"\x1b[3\x03", []string{"\x1b[3", "\x03"}, ""},
		{"\x1b", []string{"\x1b"}, ""},
		{"\x1b\x03", []string{"\x1b", "\x03"}, ""},
		{"\x1b\x1b[A", []string{"\x1b", "\x1b[A"}, ""},
		{"\x1bab", []string{"\x1ba", "b"}, ""},
	} {
		b := []byte(c.in)
		var got []string
		for n := keyLen(b); n > 0; n = keyLen(b) {
			got = append(got, string(b[:n]))
			b = b[n:]
		}
		if !reflect.DeepEqual(got, c.want) || string(b) != c.rest {
			t.Errorf("%q: got %q rest %q, want %q rest %q", c.in, got, b, c.want, c.rest)
		}
	}
}
