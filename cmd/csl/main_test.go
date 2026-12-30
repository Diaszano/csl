package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
)

func TestRunUsesDefaultWhenConfigMissing(t *testing.T) {
	var out, errb bytes.Buffer
	env := func(k string) string {
		switch k {
		case "CSL_CONFIG":
			return "/nonexistent/csl.toml"
		case "COLORTERM":
			return "truecolor"
		}
		return ""
	}
	code := run(
		strings.NewReader(
			`{"model":{"display_name":"Opus"},"workspace":{"current_dir":"/x/proj"}}`,
		),
		false,
		&out,
		&errb,
		env,
		time.Unix(0, 0),
	)
	if code != 0 || !strings.Contains(out.String(), "Opus") || errb.Len() != 0 {
		t.Fatalf("%d %q %q", code, out.String(), errb.String())
	}
}

func TestRunBadConfigFallsBackAndReportsWithDebug(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.toml")
	os.WriteFile(p, []byte("version = 9"), 0o644)
	var out, errb bytes.Buffer
	env := func(k string) string {
		switch k {
		case "CSL_CONFIG":
			return p
		case "CSL_DEBUG":
			return "1"
		}
		return ""
	}
	if run(
		strings.NewReader(
			`{"model":{"display_name":"Opus"},"workspace":{"current_dir":"/x/proj"}}`,
		),
		false,
		&out,
		&errb,
		env,
		time.Unix(0, 0),
	) != 0 {
		t.Fatal("exit")
	}
	if !strings.Contains(out.String(), "Opus") || !strings.Contains(errb.String(), "version") {
		t.Fatalf("%q %q", out.String(), errb.String())
	}
}

func TestRunBadConfigIsSilentWithoutDebug(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.toml")
	os.WriteFile(p, []byte("not toml ["), 0o644)
	var out, errb bytes.Buffer
	env := func(k string) string {
		if k == "CSL_CONFIG" {
			return p
		}
		return ""
	}
	run(strings.NewReader(`{}`), false, &out, &errb, env, time.Unix(0, 0))
	if errb.Len() != 0 {
		t.Fatalf("stderr must stay empty without CSL_DEBUG: %q", errb.String())
	}
}

func TestRunUsesUserConfig(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.toml")
	os.WriteFile(
		p,
		[]byte(
			"version = 1\ncolor_mode = \"none\"\n[[line]]\nsegments = [ { type = \"text\", text = \"hi\" }, { type = \"model\" } ]\n",
		),
		0o644,
	)
	var out bytes.Buffer
	env := func(k string) string {
		if k == "CSL_CONFIG" {
			return p
		}
		return ""
	}
	run(
		strings.NewReader(`{"model":{"display_name":"Opus"}}`),
		false,
		&out,
		io.Discard,
		env,
		time.Unix(0, 0),
	)
	if out.String() != "hi Opus" {
		t.Fatalf("%q", out.String())
	}
}

func TestRunTTYPrintsHelp(t *testing.T) {
	var out bytes.Buffer
	run(
		strings.NewReader(""),
		true,
		&out,
		io.Discard,
		func(string) string { return "" },
		time.Unix(0, 0),
	)
	if !strings.Contains(out.String(), "statusLine") {
		t.Fatal(out.String())
	}
}

func TestBinaryMatchesScript(t *testing.T) {
	if testing.Short() {
		t.Skip() //nolint:silent-skip
	}
	bin := filepath.Join(t.TempDir(), "csl"+exeSuffix())
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	in, err := os.Open("../../testdata/inputs/full.json")
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	cmd := exec.Command(bin)
	cmd.Env = []string{"CSL_CONFIG=/nonexistent", "COLORTERM=truecolor"}
	cmd.Stdin = in
	got, err := cmd.Output()
	want, _ := os.ReadFile("../../testdata/golden/catppuccin-3l/full.txt")
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("%v\n got %q\nwant %q", err, got, want)
	}
}

type panicReader struct{}

func (panicReader) Read([]byte) (int, error) { panic("boom") }

func TestRunRecoversPanic(t *testing.T) {
	env := func(k string) string {
		if k == "CSL_CONFIG" {
			return "/nonexistent"
		}
		return ""
	}
	if code := run(panicReader{}, false, io.Discard, io.Discard, env, time.Unix(0, 0)); code != 0 {
		t.Fatalf("exit %d", code)
	}
}

func TestBinaryGitRefresh(t *testing.T) {
	if testing.Short() {
		t.Skip() //nolint:silent-skip
	}
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "csl"+exeSuffix())
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	repo := filepath.Join(tmp, "repo")
	r, err := git.PlainInit(repo, false)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a"), 0o644)
	w, _ := r.Worktree()
	w.Add("a.txt")
	if _, err := w.Commit(
		"init",
		&git.CommitOptions{Author: &object.Signature{Name: "t", Email: "t@example.com"}},
	); err != nil {
		t.Fatal(err)
	}
	cfgPath, cacheDir := filepath.Join(tmp, "c.toml"), filepath.Join(tmp, "cache")
	// timeout_ms = 1: the inline status always times out, so the detached refresher must fill the cache.
	os.WriteFile(
		cfgPath,
		[]byte(
			"version = 1\ncolor_mode = \"none\"\ntimeout_ms = 1\n[[line]]\nsegments = [ { type = \"git\" } ]\n",
		),
		0o644,
	)
	render := func() string {
		cmd := exec.Command(bin)
		cmd.Env = []string{
			"CSL_CONFIG=" + cfgPath,
			"CSL_CACHE_DIR=" + cacheDir,
			"PATH=" + os.Getenv("PATH"),
		}
		cmd.Stdin = strings.NewReader(
			`{"workspace":{"current_dir":"` + filepath.ToSlash(repo) + `"}}`,
		)
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	if got := render(); got != "master" {
		t.Fatalf("first render %q", got)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		// The lock goes last: waiting for it keeps the refresher from holding files (Windows)
		// when the temp dir is removed.
		m, _ := filepath.Glob(filepath.Join(cacheDir, "git-*.json"))
		locks, _ := filepath.Glob(filepath.Join(cacheDir, "git-*.lock"))
		if len(m) == 1 && len(locks) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("refresher never wrote the cache")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got := render(); got != "✓ master" {
		t.Fatalf("second render %q", got)
	}
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}
