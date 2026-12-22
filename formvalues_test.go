package ginput

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestSaveAndLoadValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "values.json")
	want := map[string]string{"name": "Núria \"N\"", "empty": ""}

	def := FormDef{Fields: []FieldDef{{Key: "name", MaxLen: 20, Default: "x"}, {Key: "other", MaxLen: 5, Default: "y"}}}
	if err := LoadAndApplyDefaults(path, &def); err != nil || def.Fields[0].Default != "x" {
		t.Errorf("missing file: %v, %+v", err, def.Fields[0])
	}
	if _, err := LoadValues(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: got %v", err)
	}
	if err := SaveValues(path, want); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadValues(path); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, %v; want %v", got, err, want)
	}
	if err := LoadAndApplyDefaults(path, &def); err != nil || def.Fields[0].Default != want["name"] || def.Fields[1].Default != "y" {
		t.Errorf("defaults: %v, %+v", err, def.Fields)
	}
}

func TestSaveAndLoadAllValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "values.json")
	want := map[string]map[string]string{"one": {"k": "1"}, "two": {"k": "2", "date": "2026-01-02"}, "gone": {"k": "3"}}

	def := func() *MultiFormDef {
		return &MultiFormDef{Pages: []PageDef{
			{Key: "one", Fields: []FieldDef{{Key: "k", MaxLen: 5, Default: "x"}}},
			{Key: "two", Fields: []FieldDef{{Key: "k", MaxLen: 5}, {Key: "date", Type: "date"}, {Key: "new", MaxLen: 5, Default: "y"}}},
		}}
	}
	d := def()
	if err := LoadAndApplyAllDefaults(path, d); err != nil || !reflect.DeepEqual(d, def()) {
		t.Errorf("missing file: %v, %+v", err, d)
	}
	if _, err := LoadAllValues(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: got %v", err)
	}
	if err := SaveAllValues(path, want); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Errorf("permissions: %v, %v", info.Mode(), err)
	}
	if got, err := LoadAllValues(path); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, %v; want %v", got, err, want)
	}
	if err := LoadAndApplyAllDefaults(path, d); err != nil {
		t.Fatal(err)
	}
	mf, err := NewMultiFormFromDef(*d)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range mf.pages {
		p.form.beginRead()
	}
	restored := map[string]map[string]string{"one": {"k": "1"}, "two": {"k": "2", "date": "2026-01-02", "new": "y"}}
	if got := mf.collectAll(); !reflect.DeepEqual(got, restored) {
		t.Errorf("restored: got %v, want %v", got, restored)
	}

	// The file of a single form is an error, not empty values.
	if err := SaveValues(path, map[string]string{"k": "1"}); err != nil {
		t.Fatal(err)
	}
	if err := LoadAndApplyAllDefaults(path, def()); err == nil || !strings.Contains(err.Error(), "parse values") {
		t.Errorf("wrong file: got %v", err)
	}
}
