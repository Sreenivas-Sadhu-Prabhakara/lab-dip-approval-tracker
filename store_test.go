package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/lab-dip-approval-tracker/internal/labdip"
)

func TestOpenStoreOnAMissingFileCreatesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "labdips.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(store.Path()) {
		t.Fatalf("Path() = %q is not absolute", store.Path())
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("opening a missing file created it")
	}
}

func TestStoreSavesAtomicallyAndPrivately(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "labdips.json")
	store, _ := OpenStore(path)
	if err := store.Write(func(r *labdip.Register) error {
		_, err := r.PutStandard(labdip.Standard{Buyer: "B", Reference: "R"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, want 0600", info.Mode().Perm())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("left behind %d files", len(entries))
	}

	// A failed edit saves nothing.
	before, _ := os.ReadFile(path)
	if err := store.Write(func(r *labdip.Register) error {
		_, err := r.PutStandard(labdip.Standard{Buyer: "only a buyer"})
		return err
	}); err == nil {
		t.Fatal("invalid standard accepted")
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("a refused edit changed the file")
	}

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	reopened.Read(func(r *labdip.Register) {
		if len(r.Standards) != 1 || r.Counters["STD"] != 1 {
			t.Fatalf("reopened = %+v", r)
		}
	})
}

func TestOpenStoreRefusesCorruptJSONAndAcceptsEmpty(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.json")
	os.WriteFile(bad, []byte("{nope"), 0o600)
	if _, err := OpenStore(bad); err == nil {
		t.Fatal("corrupt file accepted")
	}
	empty := filepath.Join(dir, "empty.json")
	os.WriteFile(empty, nil, 0o600)
	if _, err := OpenStore(empty); err != nil {
		t.Fatalf("empty file refused: %v", err)
	}
}
