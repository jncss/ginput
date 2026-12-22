package ginput

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

const slash = string(filepath.Separator)

// testTree creates a home directory with some files, and returns it.
func testTree(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows
	for _, name := range []string{
		"data/b.csv", "data/A.CSV", "data/notes.txt", "data/.secret.csv", "data/old/x.csv", "data/Old2/deep/y.csv",
		"data/àrea/z.csv", "data/.git/config", "zeta.txt", "~odd/file.txt",
	} {
		path := filepath.Join(home, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func newFileField(fi *FileInput) *fileField {
	f := &fileField{fi: fi, textField: textField{inp: fi.inp}}
	f.fieldInit()
	return f
}

// shownLabels returns the labels that match the filter, with "/" in all systems
// and > before the selected one.
func shownLabels(b *listBox) string {
	var out []string
	for i, m := range b.matches {
		label := filepath.ToSlash(b.labels[m])
		if i == b.current {
			label = ">" + label
		}
		out = append(out, label)
	}
	return strings.Join(out, " ")
}

func TestFileList(t *testing.T) {
	home := testTree(t)
	data := filepath.Join(home, "data")
	if err := os.Symlink(filepath.Join(data, "old"), filepath.Join(data, "link")); err != nil {
		if runtime.GOOS != "windows" { // it needs special permissions there
			t.Fatal(err)
		}
		os.Mkdir(filepath.Join(data, "link"), 0700)
	}
	if runtime.GOOS != "windows" {
		for _, name := range []string{"bad\x1b[2J.csv", "new\nline.csv"} {
			if err := os.WriteFile(filepath.Join(data, name), nil, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, c := range map[string]struct {
		fi     *FileInput
		filter string
		want   string
	}{
		"all":            {NewFile(), "", "../ >àrea/ link/ old/ Old2/ A.CSV b.csv notes.txt"},
		"extension":      {NewFile().WithExtensions("Csv", ".json"), "", "../ >àrea/ link/ old/ Old2/ A.CSV b.csv"},
		"hidden":         {NewFile().WithHidden(), "", "../ >.git/ àrea/ link/ old/ Old2/ .secret.csv A.CSV b.csv notes.txt"},
		"filter by dot":  {NewFile(), ".", ">../ .git/ .secret.csv A.CSV b.csv notes.txt"},
		"hidden file":    {NewFile(), ".s", ">.secret.csv"},
		"not hidden":     {NewFile(), "secret", ""},
		"accents":        {NewFile(), "are", ">àrea/"},
		"folders":        {NewFolder(), "", ">./ ../ àrea/ link/ old/ Old2/"},
		"folders filter": {NewFolder(), "ol", ">old/ Old2/"},
		"default":        {NewFile().WithDefault("b.csv"), "", "../ àrea/ link/ old/ Old2/ A.CSV >b.csv notes.txt"},
		"default folder": {NewFile().WithDefault("old"), "", "../ >x.csv"},
		"partial name":   {NewFile().WithDefault("no"), "", ">notes.txt"},
		"not listed":     {NewFile().WithExtensions("csv").WithDefault("notes.txt"), "", "../ >àrea/ link/ old/ Old2/ A.CSV b.csv"},
		"missing folder": {NewFile().WithDefault("nope/x"), "", "../ >àrea/ link/ old/ Old2/ A.CSV b.csv notes.txt"},
	} {
		f := newFileField(c.fi.WithDir("~/data"))
		b := f.openBox()
		for _, r := range c.filter {
			b.typeRune(r)
		}
		if got := shownLabels(b); got != c.want || b.note != "" {
			t.Errorf("%s: got %q (note %q), want %q", name, got, b.note, c.want)
		}
	}
}

// TestFileListKeys uses the list without a terminal.
func TestFileListKeys(t *testing.T) {
	home := testTree(t)
	const left, right, down = "\x1b[D", "\x1b[C", "\x1b[B"
	for _, c := range []struct {
		fi   *FileInput
		keys string
		want string // value relative to home; "-" = still open
		text string // on the screen
	}{
		{NewFile(), "b.\r", "data/b.csv", "b.csv"},
		{NewFile(), "old\rx\r", "data/old/x.csv", "old/x.csv"},
		{NewFile(), "old/x\r", "data/old/x.csv", "old/x.csv"},
		{NewFile(), "old2/deep/y\t", "data/Old2/deep/y.csv", "Old2/deep/y.csv"},
		{NewFile(), "old2" + right + right + "\r", "data/Old2/deep/y.csv", "Old2/deep/y.csv"},
		{NewFile(), "/\r\r", "data/àrea/z.csv", "àrea/z.csv"}, // "/" alone does nothing
		{NewFile(), "b.c/" + right + "\r", "data/b.csv", "b.csv"},
		{NewFile(), left + "ze\r", "zeta.txt", "~/zeta.txt"},
		{NewFile(), left + "\r" + "b.\r", "data/b.csv", "b.csv"}, // back to where it was
		{NewFile(), "..\r" + "ze\r", "zeta.txt", "~/zeta.txt"},
		{NewFile(), "old\t", "-", ""}, // a folder is not a file
		{NewFile(), "nothing\r", "-", ""},
		{NewFolder(), "\r", "data", "~/data"},
		{NewFolder(), "old2\r\r", "data/Old2", "Old2"},
		{NewFolder(), "old2\t", "data/Old2", "Old2"},
		{NewFolder(), down + "\t", "", "~"},
		{NewFolder(), "nothing\r", "-", ""},
		{NewFile().WithNew(), "new.csv\r", "data/new.csv", "new.csv"},
		{NewFile().WithNew(), "old/new one.csv \r", "data/old/new one.csv", "old/new one.csv"},
		{NewFile().WithNew(), "b.\r", "data/b.csv", "b.csv"},
		{NewFile().WithDir("~"), "~\r\r", "~odd/file.txt", "./~odd/file.txt"},
	} {
		if c.fi.dir == "" {
			c.fi.WithDir("~/data")
		}
		f := newFileField(c.fi)
		b := f.openBox()
		b.height = 5
		closed := false
		for keys := []byte(c.keys); len(keys) > 0; {
			if closed {
				t.Fatalf("%q: closed before %q", c.keys, keys)
			}
			n := keyLen(keys)
			if key := keys[:n]; !f.boxKey(b, key) {
				if result, done := b.key(key); done {
					closed = f.choose(b, result)
				}
			}
			keys = keys[n:]
		}
		want := filepath.Join(home, filepath.FromSlash(c.want))
		if c.want == "-" {
			want = ""
		}
		if got := f.fieldValue(); got != want || closed != (c.want != "-") || filepath.ToSlash(string(f.buf)) != c.text {
			t.Errorf("%q: got %q shown as %q, closed %v; want %q, %q", c.keys, got, string(f.buf), closed, want, c.text)
		}
		// What is shown means the same when it is read again.
		f.fieldSetValue(f.fieldValue())
		if got := f.fieldValue(); got != want {
			t.Errorf("%q: read again as %q, want %q", c.keys, got, want)
		}
	}
}

func TestFilePaths(t *testing.T) {
	home := testTree(t)
	root := filepath.VolumeName(home) + slash
	for _, c := range []struct{ dir, typed, value, shown string }{
		{"~/data", "b.csv", "~/data/b.csv", "b.csv"},
		{"~/data", "./old/../b.csv", "~/data/b.csv", "b.csv"},
		{"~/data", "../zeta.txt", "~/zeta.txt", "~/zeta.txt"},
		{"~/data", "~/data/old", "~/data/old", "old"},
		{"~/data", "~", "~", "~"},
		{"~/data", "~x", "~/data/~x", "./~x"},
		{"~/data", "..x", "~/data/..x", "..x"},
		{"~/data", "/", "/", "/"},
		{"~/data", "/a/b", "/a/b", "/a/b"},
		{"/a", "b/c", "/a/b/c", "b/c"},
		{"/a", "", "", ""},
		{"/a", "  ", "", ""},
	} {
		native := func(path string) string {
			path = filepath.FromSlash(path)
			if startsAtHome(path) {
				return filepath.Join(home, path[1:])
			}
			if strings.HasPrefix(path, slash) {
				return filepath.Join(root, path)
			}
			return path
		}
		dir := filepath.FromSlash(c.dir)
		if strings.HasPrefix(c.dir, "/") { // on Windows, on the drive of home and not on the current one
			dir = native(c.dir)
		}
		f := newFileField(NewFile().WithDir(dir))
		f.buf = []rune(filepath.FromSlash(c.typed))
		if got := f.fieldValue(); got != native(c.value) {
			t.Errorf("%q in %q: value %q, want %q", c.typed, c.dir, got, native(c.value))
		}
		if c.value == "" {
			continue
		}
		f.fieldSetValue(filepath.FromSlash(c.typed))
		shown := filepath.FromSlash(c.shown)
		if strings.HasPrefix(c.shown, "/") {
			shown = native(c.shown)
		}
		if got := string(f.buf); got != shown {
			t.Errorf("%q in %q: shown %q, want %q", c.typed, c.dir, got, shown)
		}
	}
	// Without WithDir, relative to the current directory.
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if got := newFileField(NewFile().WithDefault("go.mod")).fieldValue(); got != filepath.Join(wd, "go.mod") {
		t.Errorf("current directory: got %q", got)
	}
}

func TestFileCheck(t *testing.T) {
	testTree(t)
	const file, folder, ext = "The file does not exist", "The folder does not exist", "The name of the file must end in .csv, .json"
	csv := func() *FileInput { return NewFile().WithExtensions(".csv", ".json") }
	for _, c := range []struct {
		fi          *FileInput
		value, want string
	}{
		{NewFile(), "", ""},
		{NewFile(), "b.csv", ""},
		{NewFile(), "nope", file},
		{NewFile(), "old", file},
		{NewFile(), "b.csv/x", file},
		{csv(), "A.CSV", ""},
		{csv(), "notes.txt", ext},
		{NewFolder(), "old", ""},
		{NewFolder(), "b.csv", folder},
		{NewFolder(), "nope", folder},
		{NewFile().WithNew(), "nope", ""},
		{NewFile().WithNew(), "b.csv", ""},
		{NewFile().WithNew(), "old", file},
		{NewFile().WithNew(), "nope/x", folder},
		{csv().WithNew(), "nope", ext},
		{csv().WithNew(), "nope.csv", ""},
		{NewFile().WithMessage("Mal"), "nope", "Mal"},
		{NewFile().WithMessage("Mal"), "b.csv", ""},
	} {
		f := newFileField(c.fi.WithDir("~/data").WithDefault(filepath.FromSlash(c.value)))
		if got := f.fieldCheck(englishMessages); got != c.want {
			t.Errorf("%q: got %q, want %q", c.value, got, c.want)
		}
	}
}

// A folder that cannot be read is shown with the reason.
func TestFileListError(t *testing.T) {
	home := testTree(t)
	f := newFileField(NewFile().WithDir("~/data"))
	b := f.openBox()
	b.typeRune('o')
	os.RemoveAll(filepath.Join(home, "data", "old"))
	f.boxKey(b, []byte("\x1b[C"))
	if b.note == "" || strings.Contains(b.note, home) || shownLabels(b) != ">../" {
		t.Errorf("note %q, list %q", b.note, shownLabels(b))
	}
	f.boxKey(b, []byte("\x1b[D"))
	if got := shownLabels(b); !strings.HasPrefix(got, "../ >àrea/") {
		t.Errorf("back: %q", got)
	}
}

func TestFileFieldWidth(t *testing.T) {
	f := newFileField(NewFile().WithPrompt("F: ").WithWidth(8).WithBrackets())
	for _, c := range []struct {
		text      string
		cols, col int
		want      string
	}{
		{"", 80, 4, "F: [        ] ▼"},
		{"abcdefgh", 80, 12, "F: [abcdefgh] ▼"},
		{"abcdefghij", 80, 12, "F: [cdefghij] ▼"},
		{"abcdefghij", 12, 11, "F: [defghij]"},
	} {
		f.buf = []rune(c.text)
		f.cursor = len(f.buf)
		f.setLayout(0, c.cols)
		var out bytes.Buffer
		w := bufio.NewWriter(&out)
		f.fieldRender(w)
		w.Flush()
		screen := newVT(1)
		screen.cols = c.cols
		screen.write(t, out.String())
		got := rowText(screen.rows[0])
		if c.cols == 12 { // too narrow for the rest: only the text matters
			got = got[:min(len(got), len("F: [defghij"))] + "]"
		}
		if got != c.want || screen.col != c.col {
			t.Errorf("%q, %d columns: %q, cursor %d; want %q, %d", c.text, c.cols, got, screen.col, c.want, c.col)
		}
	}
}

func TestFileFromJSON(t *testing.T) {
	home := testTree(t)
	var def FormDef
	if err := json.Unmarshal([]byte(`{"inputColor": "green", "fields": [
		{"key": "in", "type": "file", "dir": "~/data", "extensions": ["csv"], "default": "b.csv", "listRows": 4, "width": 20, "brackets": true, "required": true},
		{"key": "out", "type": "file", "dir": "~/data", "new": true, "hidden": true, "prompt": "Out: ", "message": "Mal"},
		{"key": "dir", "type": "folder", "default": "~/data", "offsetX": 3}
	]}`), &def); err != nil {
		t.Fatal(err)
	}
	def.ApplyDefaults(map[string]string{"out": filepath.Join(home, "nope", "x")}) // as saved by SaveValues
	f, err := NewFormFromDef(def)
	if err != nil {
		t.Fatal(err)
	}
	f.beginRead()
	want := map[string]string{
		"in": filepath.Join(home, "data", "b.csv"), "out": filepath.Join(home, "nope", "x"), "dir": filepath.Join(home, "data"),
	}
	if got := f.collect(); !reflect.DeepEqual(got, want) {
		t.Errorf("values: got %v, want %v", got, want)
	}
	in, out := f.entries[0].field.(*fileField).fi, f.entries[1].field.(*fileField).fi
	if in.listRows != 4 || in.inp.width != 20 || !in.inp.showBrackets || in.inp.inputColor != ColorGreen || in.isNew || in.showHidden {
		t.Errorf("in: %+v", in)
	}
	if !out.isNew || !out.showHidden || out.inp.prompt != "Out: " || f.entries[2].offsetX != 3 {
		t.Errorf("out: %+v", out)
	}
	if got := f.checkRules(); got == nil || got.Field != "out" || got.Message != "Mal" {
		t.Errorf("check: got %v", got)
	}
	f.SetValue("out", "")
	f.SetValue("in", "")
	if got := f.checkRules(); got == nil || got.Field != "in" || got.Message != "This field is required" {
		t.Errorf("required: got %v", got)
	}
}
