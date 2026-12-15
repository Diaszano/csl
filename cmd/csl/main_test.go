package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	code := run(strings.NewReader(`{"model":{"display_name":"Opus"},"workspace":{"current_dir":"/x/proj"}}`), false, &out, &errb, env, time.Unix(0, 0))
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
	if run(strings.NewReader(`{"model":{"display_name":"Opus"},"workspace":{"current_dir":"/x/proj"}}`), false, &out, &errb, env, time.Unix(0, 0)) != 0 {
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
	os.WriteFile(p, []byte("version = 1\ncolor_mode = \"none\"\n[[line]]\nsegments = [ { type = \"text\", text = \"hi\" }, { type = \"model\" } ]\n"), 0o644)
	var out bytes.Buffer
	env := func(k string) string {
		if k == "CSL_CONFIG" {
			return p
		}
		return ""
	}
	run(strings.NewReader(`{"model":{"display_name":"Opus"}}`), false, &out, io.Discard, env, time.Unix(0, 0))
	if out.String() != "hi Opus" {
		t.Fatalf("%q", out.String())
	}
}

func TestRunTTYPrintsHelp(t *testing.T) {
	var out bytes.Buffer
	run(strings.NewReader(""), true, &out, io.Discard, func(string) string { return "" }, time.Unix(0, 0))
	if !strings.Contains(out.String(), "statusLine") {
		t.Fatal(out.String())
	}
}

func TestBinaryMatchesScript(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	bin := filepath.Join(t.TempDir(), "csl")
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
