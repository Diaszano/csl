package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Diaszano/csl/internal/app"
	"github.com/Diaszano/csl/internal/cache"
	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/preset"
	"github.com/Diaszano/csl/internal/settings"
	"github.com/Diaszano/csl/internal/theme"
)

const (
	ok   = "✓"
	warn = "!"
	bad  = "✗"
)

const slowRender = 5 * time.Millisecond

func cmdDoctor(_ []string, e Env) int {
	failed := false
	report := func(mark, format string, a ...any) {
		failed = failed || mark == bad
		fmt.Fprintf(e.Stdout, "%s "+format+"\n", append([]any{mark}, a...)...)
	}

	cfgPath := config.Path(e.Getenv, e.GOOS)
	cfg, err := app.LoadConfig(e.Getenv, e.GOOS)
	switch {
	case err != nil:
		report(
			bad,
			"config %s: %v (the bar uses preset %s until this is fixed)",
			cfgPath,
			err,
			preset.Default,
		)
		cfg, _ = app.LoadPreset(preset.Default)
	case !fileExists(cfgPath):
		report(
			warn,
			"config %s does not exist: using preset %s (csl init creates it)",
			cfgPath,
			preset.Default,
		)
	default:
		report(ok, "config %s", cfgPath)
	}

	user := settings.Path(e.Getenv, false, e.Cwd)
	checkInstall(e, user, true, report)
	// From the home directory the project file is the user file: check it once.
	if p := settings.Path(e.Getenv, true, e.Cwd); fileExists(p) && !sameFile(p, user) {
		checkInstall(e, p, false, report)
	}

	cols := e.Getenv("COLUMNS")
	if cols == "" {
		cols = "unknown"
	}
	report(
		ok,
		"terminal: %s colors, COLUMNS %s",
		modeName(theme.DetectMode(cfg.ColorMode, e.Getenv)),
		cols,
	)

	if git := lookPath(e, "git"); git != "" {
		report(ok, "git: %s", git)
	} else {
		report(warn, "git: not on PATH, using the built-in go-git (slower on big repos)")
	}

	dir := cache.Dir(e.Getenv)
	if err := cache.Store(dir, "git-doctor.json", true); err != nil {
		report(bad, "cache %s is not writable: %v", dir, err)
	} else {
		os.Remove(filepath.Join(dir, "git-doctor.json"))
		report(ok, "cache %s", dir)
	}

	sample, _ := preset.Sample("full")
	const runs = 20
	var total, worst time.Duration
	for range runs {
		t := time.Now() //nolint:clock-seam
		renderWith(e, cfg, sample, 0)
		d := time.Since(t) //nolint:clock-seam
		total += d
		worst = max(worst, d)
	}
	avg := total / runs
	mark := ok
	if avg > slowRender {
		mark = warn
	}
	report(
		mark,
		"render: %s average, %s worst (%d runs, sample data, no git)",
		avg.Round(time.Microsecond),
		worst.Round(time.Microsecond),
		runs,
	)

	if failed {
		return 1
	}
	return 0
}

// checkInstall reports the statusLine of one settings file. required marks a missing
// statusLine as a failure (the user settings) instead of skipping it (a project file).
func checkInstall(e Env, path string, required bool, report func(mark, format string, a ...any)) {
	cur, err := settings.Current(path)
	if err != nil {
		report(bad, "statusLine: %v", err)
		return
	}
	if cur == nil {
		if required {
			report(bad, "statusLine not set in %s (run: csl install)", path)
		}
		return
	}
	var sl struct {
		Command string `json:"command"`
	}
	json.Unmarshal(cur, &sl)
	if isSelf(e, sl.Command) {
		report(ok, "statusLine in %s runs this csl", path)
		return
	}
	report(
		warn,
		"statusLine in %s runs %q, not this csl (csl install replaces it)",
		path,
		sl.Command,
	)
}

// isSelf reports whether a statusLine command is this binary (path, quoted path or bare name on PATH).
func isSelf(e Env, command string) bool {
	p := strings.TrimSpace(command)
	if len(p) >= 2 && p[0] == '\'' && p[len(p)-1] == '\'' {
		p = strings.ReplaceAll(p[1:len(p)-1], `'\''`, "'") // settings.Command's quoting
	} else {
		p = strings.Trim(p, `"`)
	}
	if p == "" || strings.ContainsAny(p, " \t") && !fileExists(p) {
		return false
	}
	if !strings.ContainsAny(p, `/\`) {
		if p = lookPath(e, p); p == "" {
			return false
		}
	}
	a, err1 := os.Stat(p)
	b, err2 := os.Stat(e.Exe)
	return err1 == nil && err2 == nil && os.SameFile(a, b)
}

// lookPath searches the Env's PATH (not the process's), so tests control it.
func lookPath(e Env, name string) string {
	if e.GOOS == "windows" && !strings.HasSuffix(name, ".exe") {
		name += ".exe"
	}
	for _, dir := range filepath.SplitList(e.Getenv("PATH")) {
		if dir == "" {
			continue
		}
		p := filepath.Join(dir, name)
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p
		}
	}
	return ""
}

func modeName(m theme.Mode) string {
	switch m {
	case theme.ModeTrue:
		return "truecolor"
	case theme.Mode256:
		return "256"
	case theme.Mode16:
		return "16"
	}
	return "no"
}

func sameFile(a, b string) bool {
	fa, errA := os.Stat(a)
	fb, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(fa, fb)
}
