package ginput

import (
	"path/filepath"
	"strings"
	"testing"
)

// The parent of a drive is the list of drives.
func TestWindowsDrives(t *testing.T) {
	root := filepath.VolumeName(t.TempDir()) + `\`
	f := newFileField(NewFile().WithDir(root))
	b := f.openBox()
	f.boxKey(b, []byte("\x1b[D"))
	if got := shownLabels(b); f.dir != "" || !strings.Contains(got, ">"+filepath.ToSlash(root)) {
		t.Fatalf("drives: %q, dir %q", got, f.dir)
	}
	f.boxKey(b, []byte("\x1b[D")) // nothing above
	if f.dir != "" {
		t.Errorf("above the drives: %q", f.dir)
	}
	f.boxKey(b, []byte("\x1b[C"))
	if !strings.EqualFold(f.dir, root) {
		t.Errorf("back in the drive: %q, want %q", f.dir, root)
	}
}
