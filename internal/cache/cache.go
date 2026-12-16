// Package cache stores small JSON entries on disk with atomic writes.
package cache

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxAge     = 24 * time.Hour
	pruneEvery = time.Hour
	marker     = ".pruned"
)

// Dir is CSL_CACHE_DIR, else the user cache dir, else the temp dir; always ending in "csl"
// unless overridden.
func Dir(getenv func(string) string) string {
	if d := getenv("CSL_CACHE_DIR"); d != "" {
		return d
	}
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "csl")
}

// Load decodes dir/name into v. A missing or corrupt file is a miss.
func Load(dir, name string, v any) bool {
	b, err := os.ReadFile(filepath.Join(dir, name))
	return err == nil && json.Unmarshal(b, v) == nil
}

// Store writes v as JSON to a temp file in dir and renames it over dir/name,
// so readers never see a half-written entry.
func Store(dir, name string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, name+".*.tmp")
	if err != nil {
		return err
	}
	_, werr := f.Write(b)
	cerr := f.Close()
	if werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Rename(f.Name(), filepath.Join(dir, name))
	}
	if werr != nil {
		os.Remove(f.Name())
	}
	return werr
}

func owned(name string) bool {
	return strings.HasPrefix(name, "git-") &&
		(strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".lock") || strings.HasSuffix(name, ".tmp"))
}

// Prune deletes entries (and orphan .tmp files) older than 24 h, at most once an hour.
func Prune(dir string, now time.Time) {
	m := filepath.Join(dir, marker)
	if fi, err := os.Stat(m); err == nil && now.Sub(fi.ModTime()) < pruneEvery {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !owned(e.Name()) {
			continue // the dir may be shared (CSL_CACHE_DIR=~/.cache): touch only csl's files
		}
		if fi, err := e.Info(); err == nil && now.Sub(fi.ModTime()) > maxAge {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
	os.WriteFile(m, nil, 0o644)
	os.Chtimes(m, now, now)
}
