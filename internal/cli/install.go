package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/preset"
	"github.com/Diaszano/csl/internal/settings"
)

func cmdInstall(args []string, e Env) int {
	fs := flags("install", e)
	name := fs.String("preset", preset.Default, "preset for a new config")
	project := fs.Bool(
		"project",
		false,
		"write ./.claude/settings.json instead of the user settings",
	)
	yes := fs.Bool("yes", false, "replace an existing statusLine without asking")
	padding := fs.Int("padding", -1, "statusLine padding (columns)")
	refresh := fs.Int("refresh-interval", 0, "statusLine refreshInterval (seconds)")
	if fs.Parse(args) != nil {
		return 2
	}
	path := settings.Path(e.Getenv, *project, e.Cwd)
	command := settings.Command(binaryPath(e), e.GOOS)

	cur, err := settings.Current(path)
	if err != nil {
		return fail(e, "%v", err)
	}
	sl := settings.StatusLine{Type: "command", Command: command}
	if cur != nil {
		var old settings.StatusLine
		json.Unmarshal(cur, &old)
		ours := old.Command == command || isSelf(e, old.Command)
		if !ours && !*yes {
			fmt.Fprintf(
				e.Stdout,
				"%s already has a statusLine:\n  %s\nReplace it? [y/N] ",
				path,
				cur,
			)
			ans, _ := bufio.NewReader(e.Stdin).ReadString('\n')
			if a := strings.ToLower(strings.TrimSpace(ans)); a != "y" && a != "yes" {
				return fail(e, "nothing changed")
			}
		}
		if ours { // a re-install keeps what an earlier run set; a flag below still wins
			sl.Padding, sl.RefreshInterval = old.Padding, old.RefreshInterval
		}
	}

	if *padding >= 0 {
		sl.Padding = padding
	}
	if *refresh > 0 {
		sl.RefreshInterval = refresh
	}
	changed, backup, err := settings.Install(path, sl, e.Now)
	if err != nil {
		return fail(e, "%v", err)
	}
	if changed {
		fmt.Fprintf(e.Stdout, "statusLine set in %s\n", path)
	} else {
		fmt.Fprintf(e.Stdout, "statusLine already set in %s: nothing to change\n", path)
	}
	if backup != "" {
		fmt.Fprintf(e.Stdout, "backup: %s\n", backup)
	}

	if cfgPath := config.Path(e.Getenv, e.GOOS); !fileExists(cfgPath) {
		if _, err := writeConfig(e, *name, false, max(*padding, 0)); err != nil {
			return fail(e, "%v", err)
		}
		fmt.Fprintf(e.Stdout, "config created: %s (preset %s)\n", cfgPath, *name)
	}

	cfg, err := pickConfig(e, "")
	if err != nil {
		return fail(e, "%v", err)
	}
	sample, _ := preset.Sample("full")
	fmt.Fprintf(e.Stdout, "\nPreview with sample data:\n%s\n", renderWith(e, cfg, sample, 0))
	if *refresh <= 0 && usesClock(cfg) {
		fmt.Fprintln(
			e.Stdout,
			"\nhint: this config has a rotator or time segment; run `csl install --refresh-interval 5` so it also updates while Claude Code is idle",
		)
	}
	return 0
}

// usesClock reports whether any segment (children included) changes with time alone.
func usesClock(cfg *config.Config) bool {
	var walk func([]config.Segment) bool
	walk = func(segs []config.Segment) bool {
		for i := range segs {
			if segs[i].Type == "rotator" || segs[i].Type == "time" || walk(segs[i].Children) {
				return true
			}
		}
		return false
	}
	for _, l := range cfg.Lines {
		if walk(l.Segments) {
			return true
		}
	}
	return false
}

func cmdUninstall(args []string, e Env) int {
	fs := flags("uninstall", e)
	project := fs.Bool(
		"project",
		false,
		"edit ./.claude/settings.json instead of the user settings",
	)
	if fs.Parse(args) != nil {
		return 2
	}
	path := settings.Path(e.Getenv, *project, e.Cwd)
	removed, backup, err := settings.Uninstall(path, e.Now)
	if err != nil {
		return fail(e, "%v", err)
	}
	if !removed {
		fmt.Fprintf(e.Stdout, "%s has no statusLine: nothing to remove\n", path)
		return 0
	}
	fmt.Fprintf(e.Stdout, "statusLine removed from %s\nbackup: %s\n", path, backup)
	return 0
}

// binaryPath prefers the PATH entry that points at this binary (e.g. Homebrew's
// bin/csl symlink, stable across upgrades) over the resolved executable path.
func binaryPath(e Env) string {
	self, err := os.Stat(e.Exe)
	if err != nil {
		return e.Exe
	}
	name := "csl"
	if e.GOOS == "windows" {
		name = "csl.exe"
	}
	for _, dir := range filepath.SplitList(e.Getenv("PATH")) {
		if dir == "" {
			continue
		}
		p := filepath.Join(dir, name)
		if fi, err := os.Stat(p); err == nil && os.SameFile(fi, self) {
			if abs, err := filepath.Abs(p); err == nil {
				return abs
			}
		}
	}
	// Run by its versioned Homebrew path: <prefix>/bin/csl survives the next upgrade.
	for _, keg := range []string{"/Cellar/", "/Caskroom/"} {
		if prefix, _, found := strings.Cut(filepath.ToSlash(e.Exe), keg); found {
			p := filepath.Join(prefix, "bin", name)
			if fi, err := os.Stat(p); err == nil && os.SameFile(fi, self) {
				return p
			}
		}
	}
	return e.Exe
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
