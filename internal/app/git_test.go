package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"

	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/input"
)

func gitRepo(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	r, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o644)
	w, _ := r.Worktree()
	w.Add("a.txt")
	sig := &object.Signature{Name: "t", Email: "t@example.com", When: time.Unix(0, 0)}
	if _, err := w.Commit("init", &git.CommitOptions{Author: sig}); err != nil {
		t.Fatal(err)
	}
	return dir
}

func session(t testing.TB, dir string) *input.Session {
	b, _ := json.Marshal(map[string]any{
		"model":     map[string]any{"display_name": "Opus"},
		"workspace": map[string]any{"current_dir": dir},
	})
	return input.Decode(strings.NewReader(string(b)))
}

func noSpawn(t *testing.T) *int {
	n := 0
	old := Spawn
	Spawn = func(string) { n++ }
	t.Cleanup(func() { Spawn = old })
	return &n
}

func TestRenderWithGitRepo(t *testing.T) {
	noSpawn(t)
	dir, cdir := gitRepo(t), t.TempDir()
	env := func(k string) string {
		if k == "CSL_CACHE_DIR" {
			return cdir
		}
		return ""
	}
	cfg := loadPreset(t, "catppuccin-3l")
	cfg.TimeoutMS = 30000 // a slow runner must not turn this into a test of the timeout
	now := time.Now()
	first := strings.SplitN(stripANSI(string(Render(cfg, session(t, dir), env, now))), "\n", 2)[0]
	if !strings.Contains(first, "(✓ master)") {
		t.Fatalf("%q", first)
	}
	os.WriteFile(filepath.Join(dir, "b.txt"), []byte("b"), 0o644)
	first = strings.SplitN(stripANSI(string(Render(cfg, session(t, dir), env, now.Add(6*time.Second)))), "\n", 2)[0]
	if !strings.Contains(first, "(✗ master)") {
		t.Fatalf("%q", first)
	}
}

func TestRenderNoGitSegmentNoCache(t *testing.T) {
	noSpawn(t)
	dir, cdir := gitRepo(t), t.TempDir()
	env := func(k string) string {
		if k == "CSL_CACHE_DIR" {
			return cdir
		}
		return ""
	}
	Render(loadPreset(t, "minimal"), session(t, dir), env, time.Now())
	if files, _ := os.ReadDir(cdir); len(files) != 0 {
		t.Fatalf("cache touched without a git segment: %v", files)
	}
}

func TestRenderGitInsideGroup(t *testing.T) {
	noSpawn(t)
	dir, cdir := gitRepo(t), t.TempDir()
	env := func(k string) string {
		if k == "CSL_CACHE_DIR" {
			return cdir
		}
		return ""
	}
	cfg := loadPreset(t, "minimal")
	cfg.Lines[0].Segments = append(cfg.Lines[0].Segments, config.Segment{
		Type: "group", Children: []config.Segment{{Type: "git", Show: []string{"branch"}}},
	})
	got := stripANSI(string(Render(cfg, session(t, dir), env, time.Now())))
	if !strings.Contains(got, "master") {
		t.Fatalf("%q", got)
	}
}

func BenchmarkRenderWithGit(b *testing.B) {
	dir := gitRepo(b)
	cdir := b.TempDir()
	env := func(k string) string {
		if k == "CSL_CACHE_DIR" {
			return cdir
		}
		return ""
	}
	cfg := loadPreset(b, "catppuccin-3l")
	in := session(b, dir)
	now := time.Now()
	Render(cfg, in, env, now)
	for b.Loop() {
		Render(cfg, in, env, now)
	}
}
