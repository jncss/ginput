package ginput

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// Without a terminal, Read must say so without reading or drawing anything.
func TestNotTerminal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "input")
	if err := os.WriteFile(path, []byte("abc\r"), 0600); err != nil {
		t.Fatal(err)
	}
	pipe, pipeW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer pipe.Close()
	defer pipeW.Close()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	for name, read := range map[string]func(in *os.File, out io.Writer) (any, error){
		"Input": func(in *os.File, out io.Writer) (any, error) { return New(5).WithInput(in).WithOutput(out).Read() },
		"NumericInput": func(in *os.File, out io.Writer) (any, error) {
			return NewNumeric(5, 0).WithInput(in).WithOutput(out).Read()
		},
		"SelectInput": func(in *os.File, out io.Writer) (any, error) {
			return NewSelect("a").WithInput(in).WithOutput(out).Read()
		},
		"BoolInput": func(in *os.File, out io.Writer) (any, error) { return NewBool().WithInput(in).WithOutput(out).Read() },
		"DateInput": func(in *os.File, out io.Writer) (any, error) {
			return NewDate("YYYY-MM-DD").WithInput(in).WithOutput(out).Read()
		},
		"MultiSelectInput": func(in *os.File, out io.Writer) (any, error) {
			return NewMultiSelect("a").WithInput(in).WithOutput(out).Read()
		},
		"FileInput": func(in *os.File, out io.Writer) (any, error) { return NewFile().WithInput(in).WithOutput(out).Read() },
		"Form": func(in *os.File, out io.Writer) (any, error) {
			return NewForm().Add("k", New(5)).WithInput(in).WithOutput(out).Read()
		},
		"MultiForm": func(in *os.File, out io.Writer) (any, error) {
			return NewMultiForm().AddPage(NewPage("p").Add("k", New(5))).WithInput(in).WithOutput(out).Read()
		},
	} {
		for kind, in := range map[string]*os.File{"file": file, "pipe": pipe} {
			var out bytes.Buffer
			if _, err := read(in, &out); !errors.Is(err, ErrNotTerminal) {
				t.Errorf("%s, %s: got %v, want ErrNotTerminal", name, kind, err)
			}
			if out.Len() > 0 {
				t.Errorf("%s, %s: drawn %q", name, kind, out.String())
			}
		}
	}
	if rest, err := io.ReadAll(file); err != nil || string(rest) != "abc\r" {
		t.Errorf("input left: %q, %v", rest, err)
	}
}
