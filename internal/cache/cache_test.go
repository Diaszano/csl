package cache

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

type rec struct{ A int }

func TestStoreLoadRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sub")
	if err := Store(dir, "x.json", rec{7}); err != nil {
		t.Fatal(err)
	}
	var r rec
	if !Load(dir, "x.json", &r) || r.A != 7 {
		t.Fatalf("got %v", r)
	}
}

func TestLoadCorruptIsMiss(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "x.json"), []byte(`{"a":`), 0o644)
	var r rec
	if Load(dir, "x.json", &r) {
		t.Fatal("corrupt file loaded")
	}
}

func TestLoadMissingIsMiss(t *testing.T) {
	var r rec
	if Load(t.TempDir(), "nope.json", &r) {
		t.Fatal("missing file loaded")
	}
}

func TestStoreLeavesNoTmp(t *testing.T) {
	dir := t.TempDir()
	Store(dir, "x.json", rec{1})
	tmp, _ := filepath.Glob(filepath.Join(dir, "*.tmp"))
	if len(tmp) != 0 {
		t.Fatalf("leftover tmp: %v", tmp)
	}
}

func TestPruneRemovesOldOnlyHourly(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	old := filepath.Join(dir, "git-old.json")
	fresh := filepath.Join(dir, "git-fresh.json")
	os.WriteFile(old, nil, 0o644)
	os.WriteFile(fresh, nil, 0o644)
	os.Chtimes(old, now.Add(-25*time.Hour), now.Add(-25*time.Hour))
	os.Chtimes(fresh, now.Add(-time.Hour), now.Add(-time.Hour))

	Prune(dir, now)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("old entry kept")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatal("fresh entry removed")
	}

	os.WriteFile(old, nil, 0o644)
	os.Chtimes(old, now.Add(-25*time.Hour), now.Add(-25*time.Hour))
	Prune(dir, now.Add(30*time.Minute))
	if _, err := os.Stat(old); err != nil {
		t.Fatal("pruned twice within the hour")
	}
}

func TestDirEnvOverride(t *testing.T) {
	env := func(k string) string {
		if k == "CSL_CACHE_DIR" {
			return "/x/y"
		}
		return ""
	}
	if got := Dir(env); got != "/x/y" {
		t.Fatalf("got %q", got)
	}
	if got := Dir(func(string) string { return "" }); filepath.Base(got) != "csl" {
		t.Fatalf("default dir %q", got)
	}
}

func TestPruneKeepsForeignFiles(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	old := now.Add(-48 * time.Hour)
	for _, n := range []string{"notes.txt", "other.tmp", "git-ab.json", "git-ab.lock", "git-ab.json.123.tmp"} {
		os.WriteFile(filepath.Join(dir, n), nil, 0o644)
		os.Chtimes(filepath.Join(dir, n), old, old)
	}
	Prune(dir, now)
	left, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(left) != 3 { // notes.txt, other.tmp and the marker
		t.Fatalf("left %v", left)
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err != nil {
		t.Fatal("foreign file deleted")
	}
}
