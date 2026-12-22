// Package ginput – FileInput: a path that can be typed or chosen from a list.
package ginput

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	defaultFileWidth = 40
	maxPathLen       = 4096
)

// FileInput is a field for the path of a file or folder. The path can be typed,
// or chosen from a list that shows the contents of a folder:
//
//	File: ~/data/re   1/2
//	      > reports/
//	        readme.txt
//
// The field is edited like an Input. Ctrl-O opens the list, and so does Space if
// the field is empty; without a form it is open from the start. Keys in the list:
//   - text          : filter, ignoring case and accents
//   - Enter         : open the folder, or choose the file and close the list
//   - → or /        : open the folder
//   - ←             : go to the parent folder
//   - Tab           : like Enter, and go to the next field (Shift-Tab: previous)
//   - the others    : as in SelectInput.WithList
//
// To choose a folder (see NewFolder), press Enter on "./", which is the folder
// shown, or Tab on another one.
//
// Files whose name starts with a dot are listed only if the filter does too, or
// after WithHidden. Those with control characters in the name are never listed.
//
// The value is always an absolute path, or empty. A path typed by the user is
// relative to the starting folder (see WithDir), and ~ is the home directory.
//
// The field can be left empty, but otherwise the file must exist: a Form shows a
// message on submit, as with a Rule, and Read shows it next to the field.
type FileInput struct {
	inp        *Input
	folder     bool // choose folders instead of files
	dir        string
	extensions []string // in lower case, with the dot; empty = all
	isNew      bool     // the file may not exist yet
	showHidden bool
	listRows   int
	message    string // replaces the messages for invalid paths if not empty
}

// NewFile creates a FileInput to choose a file.
func NewFile() *FileInput {
	inp := New(maxPathLen)
	inp.width, inp.hint = defaultFileWidth, " ▼"
	return &FileInput{inp: inp, listRows: defaultListRows}
}

// NewFolder creates a FileInput to choose a folder.
func NewFolder() *FileInput {
	fi := NewFile()
	fi.folder = true
	return fi
}

// WithPrompt sets the text displayed before the path.
// Returns the same *FileInput so calls can be chained.
func (fi *FileInput) WithPrompt(prompt string) *FileInput {
	fi.inp.WithPrompt(prompt)
	return fi
}

// WithBrackets surrounds the field with '[' and ']'.
// Returns the same *FileInput so calls can be chained.
func (fi *FileInput) WithBrackets() *FileInput {
	fi.inp.WithBrackets()
	return fi
}

// WithWidth sets the width of the field in columns (default 40). A longer path
// scrolls inside it.
// Returns the same *FileInput so calls can be chained.
func (fi *FileInput) WithWidth(cols int) *FileInput {
	fi.inp.width = max(cols, 1)
	return fi
}

// WithDefault sets the initial path.
// Returns the same *FileInput so calls can be chained.
func (fi *FileInput) WithDefault(path string) *FileInput {
	fi.inp.WithDefault(path)
	return fi
}

// WithDir sets the folder where the list starts, and to which the typed paths
// are relative. The default is the current directory. It can start with ~.
// Returns the same *FileInput so calls can be chained.
func (fi *FileInput) WithDir(dir string) *FileInput {
	fi.dir = dir
	return fi
}

// WithExtensions accepts and lists only files whose name ends in one of the
// given extensions, such as ".csv", ignoring case.
// Returns the same *FileInput so calls can be chained.
func (fi *FileInput) WithExtensions(extensions ...string) *FileInput {
	fi.extensions = nil
	for _, e := range extensions {
		fi.extensions = append(fi.extensions, "."+strings.ToLower(strings.TrimPrefix(e, ".")))
	}
	return fi
}

// WithNew also accepts a file that does not exist, in a folder that does, for
// example to save something. In the list, type its name and press Enter when
// nothing matches it. If the file exists, it is up to the program to ask before
// writing over it.
// Returns the same *FileInput so calls can be chained.
func (fi *FileInput) WithNew() *FileInput {
	fi.isNew = true
	return fi
}

// WithHidden always lists the files whose name starts with a dot.
// Returns the same *FileInput so calls can be chained.
func (fi *FileInput) WithHidden() *FileInput {
	fi.showHidden = true
	return fi
}

// WithList sets how many rows the list has (default 10). It has fewer if the
// terminal is too short.
// Returns the same *FileInput so calls can be chained.
func (fi *FileInput) WithList(rows int) *FileInput {
	if rows <= 0 {
		rows = defaultListRows
	}
	fi.listRows = rows
	return fi
}

// WithMessage sets the text shown when the path is not accepted, whatever the
// reason. To translate the messages of all fields of a form, see WithMessages.
// Returns the same *FileInput so calls can be chained.
func (fi *FileInput) WithMessage(text string) *FileInput {
	fi.message = text
	return fi
}

// WithPromptColor sets the ANSI color used to render the prompt text.
// Returns the same *FileInput so calls can be chained.
func (fi *FileInput) WithPromptColor(c Color) *FileInput {
	fi.inp.WithPromptColor(c)
	return fi
}

// WithInputColor sets the ANSI color used to render the path and the list.
// Returns the same *FileInput so calls can be chained.
func (fi *FileInput) WithInputColor(c Color) *FileInput {
	fi.inp.WithInputColor(c)
	return fi
}

// WithInput sets the file used for reading keystrokes (default: os.Stdin).
// Must be a *os.File because terminal raw mode requires a file descriptor.
// Returns the same *FileInput so calls can be chained.
func (fi *FileInput) WithInput(f *os.File) *FileInput {
	fi.inp.WithInput(f)
	return fi
}

// WithOutput sets the writer used for rendering (default: os.Stdout).
// Returns the same *FileInput so calls can be chained.
func (fi *FileInput) WithOutput(w io.Writer) *FileInput {
	fi.inp.WithOutput(w)
	return fi
}

// Read puts the terminal into raw mode, lets the user choose, and returns the
// absolute path, or "" if the field is left empty.
//
// Errors:
//   - ErrInterrupt  when Ctrl-C is pressed.
//   - ErrEOF        when Ctrl-D is pressed with an empty field.
//   - ErrNotTerminal if the input is not a terminal.
//   - Any OS-level read error.
func (fi *FileInput) Read() (string, error) {
	restore, err := rawMode(fi.inp.in)
	if err != nil {
		return "", err
	}
	defer restore()

	w := bufio.NewWriter(fi.inp.out)
	f := &fileField{fi: fi, textField: textField{inp: fi.inp}}
	f.fieldInit()
	kr := newKeyReader(fi.inp.in)
	defer kr.close()
	defer func() { fi.inp.note = "" }()
	cols := kr.cols
	render := func() {
		fi.inp.cols = kr.cols
		f.fieldRender(w)
	}
	render()
	w.Flush()

	host := soloHost(w, kr, f, &cols, render)
	result, key := keyOpen, []byte(nil)
	for {
		if result == keyOpen {
			if result, err = openList(w, kr, f, key, host); err != nil {
				return "", err
			}
			if result == keyNext || result == keyPrev { // there is no other field
				result = keyConfirm
			}
		}
		switch result {
		case keyConfirm:
			if fi.inp.note = f.fieldCheck(englishMessages); fi.inp.note != "" {
				render()
				break
			}
			f.fieldRenderClean(w)
			fmt.Fprint(w, "\r\n")
			w.Flush()
			return f.fieldValue(), nil
		case keyInterrupt:
			fmt.Fprint(w, "\r\n")
			w.Flush()
			return "", ErrInterrupt
		case keyEOF:
			fmt.Fprint(w, "\r\n")
			w.Flush()
			return "", ErrEOF
		}
		w.Flush()

		msg, event := kr.wait(nil)
		if event == eventResize {
			cols = kr.cols
			render()
			result = keyNone
			continue
		}
		if msg.err != nil {
			return "", msg.err
		}
		if fi.inp.note != "" { // the previous complaint no longer applies
			fi.inp.note = ""
			render()
		}
		key = msg.data
		result = f.fieldKey(key, w)
	}
}

// ── paths ─────────────────────────────────────────────────────────────────────

// startsAtHome reports whether path starts with ~ as a whole element.
func startsAtHome(path string) bool {
	return path == "~" || len(path) > 1 && path[0] == '~' && os.IsPathSeparator(path[1])
}

// start returns the absolute path of the starting folder.
func (fi *FileInput) start() string {
	dir := fi.dir
	if startsAtHome(dir) {
		if home, err := os.UserHomeDir(); err == nil {
			dir = filepath.Join(home, dir[1:])
		}
	}
	if abs, err := filepath.Abs(dir); err == nil {
		return abs
	}
	return dir
}

// resolve returns the absolute path that text means.
func (fi *FileInput) resolve(text string) string {
	if startsAtHome(text) {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, text[1:])
		}
	}
	switch {
	case filepath.IsAbs(text):
		return filepath.Clean(text)
	case text != "" && os.IsPathSeparator(text[0]): // on Windows, \dir has no drive
		return filepath.Clean(filepath.VolumeName(fi.start()) + text)
	}
	return filepath.Join(fi.start(), text)
}

// inside returns path relative to dir, if it is dir or is inside it.
func inside(dir, path string) (rel string, ok bool) {
	rel, err := filepath.Rel(dir, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}

// shorten returns an absolute path with ~ instead of the home directory.
func shorten(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) || filepath.Dir(home) == home {
		return path
	}
	if rel, ok := inside(home, path); ok {
		return filepath.Join("~", rel)
	}
	return path
}

// display returns the shortest text that resolve turns into an absolute path.
func (fi *FileInput) display(path string) string {
	rel, ok := inside(fi.start(), path)
	if !ok || rel == "." {
		return shorten(path)
	}
	if strings.HasPrefix(rel, "~") { // a file with that name, not the home
		return "." + string(filepath.Separator) + rel
	}
	return rel
}

// parentDir returns the folder that contains dir, and whether there is one. On
// Windows the drives are in a folder of their own, "".
func parentDir(dir string) (string, bool) {
	if dir == "" {
		return "", false
	}
	if parent := filepath.Dir(dir); parent != dir {
		return parent, true
	}
	return "", runtime.GOOS == "windows"
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// ── formField and listField implementation ────────────────────────────────────

// fileField wraps *FileInput with its state for use inside a Form.
type fileField struct {
	textField
	fi      *FileInput
	dir     string      // shown in the open list
	entries []fileEntry // of dir
}

// fileEntry is a file or folder in the list. "." and ".." have those names.
type fileEntry struct {
	name  string
	isDir bool
}

func (f *fileField) fieldInit() {
	f.buf, f.cursor = nil, 0
	f.fieldSetValue(f.fi.inp.defaultVal)
}

func (f *fileField) fieldValue() string {
	if f.fieldEmpty() {
		return ""
	}
	return f.fi.resolve(string(f.buf))
}

func (f *fileField) fieldSetValue(val string) {
	if val != "" {
		val = f.fi.display(f.fi.resolve(val))
	}
	f.textField.fieldSetValue(val)
}

func (f *fileField) fieldKey(b []byte, w *bufio.Writer) keyResult {
	if string(b) == "\x0f" || string(b) == " " && len(f.buf) == 0 {
		return keyOpen
	}
	return f.textField.fieldKey(b, w)
}

// fieldCheck returns why the path is not acceptable, or "" if it is.
func (f *fileField) fieldCheck(m Messages) string {
	path := f.fieldValue()
	if path == "" {
		return ""
	}
	message := ""
	info, err := os.Stat(path)
	switch {
	case f.fi.folder:
		if err != nil || !info.IsDir() {
			message = m.Folder
		}
	case err == nil && info.IsDir():
		message = m.File
	case err != nil && !(f.fi.isNew && errors.Is(err, fs.ErrNotExist)):
		message = m.File
	case err != nil && !isDir(filepath.Dir(path)):
		message = m.Folder
	case !f.fi.hasExtension(path):
		message = fillIn(m.Extension, "extensions", strings.Join(f.fi.extensions, ", "))
	}
	if message != "" && f.fi.message != "" {
		message = f.fi.message
	}
	return message
}

func (fi *FileInput) hasExtension(name string) bool {
	if len(fi.extensions) == 0 {
		return true
	}
	name = strings.ToLower(name)
	for _, e := range fi.extensions {
		if strings.HasSuffix(name, e) {
			return true
		}
	}
	return false
}

// openBox opens the list in the folder of the current path. If its last part
// does not exist, it becomes the filter.
func (f *fileField) openBox() *listBox {
	b := &listBox{
		drawFirst:  f.drawFirst,
		indent:     f.inp.marginLeft + textWidth(f.inp.prompt),
		inputColor: f.inp.inputColor,
		maxRows:    f.fi.listRows,
		maxFilter:  -1,
		free:       f.fi.isNew && !f.fi.folder,
	}
	path := f.fieldValue()
	parent := filepath.Dir(path)
	switch {
	case path == "":
		f.show(b, f.fi.start(), "")
	case isDir(path):
		f.show(b, path, "")
	case isDir(parent):
		f.show(b, parent, filepath.Base(path))
		if _, err := os.Lstat(path); err != nil {
			b.filter = []rune(filepath.Base(path))
			b.update()
		}
	default:
		f.show(b, f.fi.start(), "")
	}
	return b
}

// show lists the contents of dir, with the entry called selected, if any.
func (f *fileField) show(b *listBox, dir, selected string) {
	entries, err := f.fi.list(dir)
	if err != nil {
		var pathErr *fs.PathError
		if errors.As(err, &pathErr) {
			err = pathErr.Err // without the path, which is already on the screen
		}
		b.note = printable(err.Error())
	}
	f.dir, f.entries = dir, entries
	var labels []string
	var hidden []bool
	first, current := -1, -1 // the first one after "..", and the selected one
	for i, e := range entries {
		label := e.name
		if e.isDir && !strings.HasSuffix(label, string(filepath.Separator)) {
			label += string(filepath.Separator)
		}
		labels = append(labels, label)
		special := e.name == "." || e.name == ".."
		hidden = append(hidden, e.name[0] == '.' && !special && !f.fi.showHidden)
		if e.name == selected {
			current = i
		}
		if first < 0 && !special && !hidden[i] {
			first = i
		}
	}
	if current < 0 && !f.fi.folder { // in a folder field, start on "."
		current = first
	}
	b.setOptions(labels, hidden, max(current, 0))
}

// list returns the entries of dir that can be chosen or opened: "." to choose
// it, "..", folders, and files. If it cannot be read completely, it returns what
// is known and an error.
func (fi *FileInput) list(dir string) ([]fileEntry, error) {
	var special, entries []fileEntry
	if fi.folder && dir != "" {
		special = append(special, fileEntry{".", true})
	}
	if _, ok := parentDir(dir); ok {
		special = append(special, fileEntry{"..", true})
	}
	if dir == "" {
		return windowsDrives(), nil
	}
	files, err := os.ReadDir(dir)
	for _, file := range files {
		e := fileEntry{file.Name(), file.IsDir()}
		if !e.isDir && !file.Type().IsRegular() { // follow links
			e.isDir = isDir(filepath.Join(dir, e.name))
		}
		if !e.isDir && (fi.folder || !fi.hasExtension(e.name)) || printable(e.name) != e.name {
			continue
		}
		entries = append(entries, e)
	}
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.isDir != b.isDir {
			return a.isDir
		}
		return foldText(a.name) < foldText(b.name)
	})
	return append(special, entries...), err
}

func windowsDrives() []fileEntry {
	var drives []fileEntry
	for c := 'A'; c <= 'Z'; c++ {
		if root := string(c) + `:\`; isDir(root) {
			drives = append(drives, fileEntry{root, true})
		}
	}
	return drives
}

// printable returns s without what could damage the screen: control characters
// and invalid UTF-8.
func printable(s string) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

// up shows the parent folder, with the current one selected.
func (f *fileField) up(b *listBox) {
	if parent, ok := parentDir(f.dir); ok {
		name := filepath.Base(f.dir)
		if parent == "" { // a drive
			name = f.dir
		}
		f.show(b, parent, name)
	}
}

// enter shows the folder of entry e.
func (f *fileField) enter(b *listBox, e fileEntry) {
	switch e.name {
	case ".":
	case "..":
		f.up(b)
	default:
		f.show(b, filepath.Join(f.dir, e.name), "")
	}
}

func (f *fileField) boxKey(b *listBox, key []byte) bool {
	k := string(key)
	switch {
	case k == "\x1b[D":
		f.up(b)
	case k == "\x1b[C", len(k) == 1 && os.IsPathSeparator(k[0]):
		if i := b.selected(); i >= 0 && f.entries[i].isDir && (k == "\x1b[C" || len(b.filter) > 0) {
			f.enter(b, f.entries[i])
		}
	default:
		return false
	}
	return true
}

func (f *fileField) choose(b *listBox, result keyResult) bool {
	path := ""
	if i := b.selected(); i < 0 { // a new file
		if path = strings.TrimSpace(string(b.filter)); path == "" || f.dir == "" {
			return false
		}
		path = filepath.Join(f.dir, path)
	} else {
		e := f.entries[i]
		if e.isDir && (!f.fi.folder || e.name != "." && result == keyConfirm) {
			f.enter(b, e)
			return false
		}
		path = filepath.Join(f.dir, e.name)
	}
	f.textField.fieldSetValue(f.fi.display(path))
	f.cursor = len(f.buf)
	return true
}

// drawFirst draws the first row of the open list: the folder and the filter. If
// they do not fit, the start is left out.
func (f *fileField) drawFirst(w *bufio.Writer, filter, counter string, cols int) (column, width int) {
	inp := f.inp
	fmt.Fprint(w, "\r\033[K", noWrap)
	if inp.marginLeft > 0 {
		fmt.Fprintf(w, "\033[%dC", inp.marginLeft)
	}
	colorWrap(w, inp.promptColor, inp.prompt)
	column = inp.marginLeft + textWidth(inp.prompt)

	dir := f.dir
	if dir != "" {
		if dir = shorten(dir); !os.IsPathSeparator(dir[len(dir)-1]) {
			dir += string(filepath.Separator)
		}
	}
	counter = " " + counter
	text := []rune(dir + filter)
	if cols > 0 {
		room := max(cols-column-textWidth(counter)-1, 1)
		if textWidth(string(text)) > room {
			for len(text) > 0 && textWidth(string(text)) > room-1 {
				text = text[1:]
			}
			text = append([]rune{'…'}, text...)
		}
	}
	colorWrap(w, inp.inputColor, string(text))
	colorWrap(w, "\033[2m", counter)
	fmt.Fprint(w, wrap)
	column += textWidth(string(text))
	return column, column + textWidth(counter)
}
