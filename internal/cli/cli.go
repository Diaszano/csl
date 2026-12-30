// Package cli implements the csl subcommands (everything except the render itself).
package cli

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/Diaszano/gocore/errorsx"

	"github.com/Diaszano/csl/internal/app"
	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/input"
	"github.com/Diaszano/csl/internal/preset"
	"github.com/Diaszano/csl/internal/render"
	"github.com/Diaszano/csl/internal/settings"
	"github.com/Diaszano/csl/internal/theme"
)

// Env is everything a command touches outside the filesystem, so tests need no real process.
type Env struct {
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	Getenv         func(string) string
	Now            time.Time
	Exe, GOOS, Cwd string
}

// Version and Commit are set with -ldflags at release time.
var Version, Commit = "dev", ""

const usage = `csl: status line for Claude Code

Usage:
  csl                       render the status line (reads the session JSON on stdin)
  csl edit [--config file]  open the builder in the terminal
  csl install [--preset name] [--project] [--yes] [--padding N] [--refresh-interval N]
  csl uninstall [--project]
  csl init [--preset name] [--force]
  csl preview [--sample name | --input file] [--preset name] [--width N]
  csl themes | presets      list built-in themes and presets
  csl doctor                check config, installation, terminal, git and speed
  csl export                print the current design as a shareable string
  csl import <string> [--force]
  csl version
`

type command func(args []string, e Env) int

var commands map[string]command

func init() {
	commands = map[string]command{
		"version":   cmdVersion,
		"init":      cmdInit,
		"preview":   cmdPreview,
		"themes":    cmdThemes,
		"presets":   cmdPresets,
		"install":   cmdInstall,
		"uninstall": cmdUninstall,
		"export":    cmdExport,
		"import":    cmdImport,
		"doctor":    cmdDoctor,
		"edit":      cmdEdit,
	}
}

// Main runs a subcommand. args excludes the program name. Exit codes: 0 ok, 1 failure, 2 usage.
func Main(args []string, e Env) int {
	if len(args) == 0 {
		fmt.Fprint(e.Stderr, usage)
		return 2
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprint(e.Stdout, usage)
		return 0
	}
	cmd, ok := commands[args[0]]
	if !ok {
		fmt.Fprintf(e.Stderr, "csl: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
	return cmd(args[1:], e)
}

func flags(name string, e Env) *flag.FlagSet {
	fs := flag.NewFlagSet("csl "+name, flag.ContinueOnError)
	fs.SetOutput(e.Stderr)
	return fs
}

func fail(e Env, format string, a ...any) int {
	fmt.Fprintf(e.Stderr, "csl: "+format+"\n", a...)
	return 1
}

func cmdVersion(_ []string, e Env) int {
	commit := Commit
	if commit == "" {
		if bi, ok := debug.ReadBuildInfo(); ok {
			for _, s := range bi.Settings {
				if s.Key == "vcs.revision" {
					commit = s.Value[:min(12, len(s.Value))]
				}
			}
		}
	}
	if commit == "" {
		commit = "unknown"
	}
	fmt.Fprintf(e.Stdout, "csl %s (%s)\n", Version, commit)
	return 0
}

func cmdInit(args []string, e Env) int {
	fs := flags("init", e)
	name := fs.String("preset", preset.Default, "preset to start from")
	force := fs.Bool("force", false, "overwrite an existing config")
	if fs.Parse(args) != nil {
		return 2
	}
	path, err := writeConfig(e, *name, *force, 0)
	if err != nil {
		return fail(e, "%v", err)
	}
	fmt.Fprintf(e.Stdout, "wrote %s (preset %s)\n", path, *name)
	return 0
}

// writeConfig writes a preset as the user's config. padding > 0 sets the padding key.
func writeConfig(e Env, name string, force bool, padding int) (string, error) {
	b, err := preset.Config(name)
	if err != nil {
		return "", err
	}
	path := config.Path(e.Getenv, e.GOOS)
	if _, err := os.Stat(path); err == nil && !force {
		return "", errorsx.Errorf("%s already exists (use --force to overwrite)", path)
	}
	if padding > 0 {
		b = bytes.Replace(
			b,
			[]byte("version = 1\n"),
			fmt.Appendf(nil, "version = 1\npadding = %d\n", padding),
			1,
		)
	}
	return path, writeFile(path, b)
}

// writeFile replaces the config atomically, keeping the mode of an existing file.
func writeFile(path string, data []byte) error {
	mode := fs.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return settings.WriteAtomic(path, data, mode)
}

func cmdPreview(args []string, e Env) int {
	fs := flags("preview", e)
	in := fs.String("input", "", "session JSON file")
	sample := fs.String(
		"sample",
		"full",
		"built-in sample: "+strings.Join(preset.SampleNames(), ", "),
	)
	name := fs.String("preset", "", "built-in preset (default: your config)")
	width := fs.Int("width", 0, "terminal columns (0: no truncation)")
	if fs.Parse(args) != nil {
		return 2
	}
	var data []byte
	var err error
	if *in != "" {
		data, err = os.ReadFile(*in)
	} else {
		data, err = preset.Sample(*sample)
	}
	if err != nil {
		return fail(e, "%v", err)
	}
	cfg, err := pickConfig(e, *name)
	if err != nil {
		return fail(e, "%v", err)
	}
	fmt.Fprintf(e.Stdout, "%s\n", renderWith(e, cfg, data, *width))
	return 0
}

// pickConfig is the named preset, or the user's config falling back to the default with a warning.
func pickConfig(e Env, name string) (*config.Config, error) {
	if name != "" {
		return app.LoadPreset(name)
	}
	cfg, err := app.LoadConfig(e.Getenv, e.GOOS)
	if err != nil {
		fmt.Fprintf(
			e.Stderr,
			"csl: your config is invalid (%v); showing preset %s\n",
			err,
			preset.Default,
		)
		return app.LoadPreset(preset.Default)
	}
	return cfg, nil
}

// renderWith renders a session JSON with width as COLUMNS (0 keeps the environment's).
func renderWith(e Env, cfg *config.Config, session []byte, width int) []byte {
	env := e.Getenv
	if width > 0 {
		env = func(k string) string {
			if k == "COLUMNS" {
				return strconv.Itoa(width)
			}
			return e.Getenv(k)
		}
	}
	return app.Render(cfg, input.Decode(bytes.NewReader(session)), env, e.Now)
}

func cmdThemes(_ []string, e Env) int {
	mode := theme.DetectMode("auto", e.Getenv)
	for _, n := range preset.ThemeNames() {
		th, err := preset.Theme(n)
		if err != nil {
			continue
		}
		items := []render.Item{{Spans: []render.Span{{Text: fmt.Sprintf("%-18s", n)}}}}
		for _, k := range theme.RequiredKeys {
			st, _ := theme.ParseStyle(k, th)
			items = append(items, render.Item{Spans: []render.Span{{Text: "██", Style: st}}})
		}
		var b bytes.Buffer
		render.Write(&b, items, "", mode)
		fmt.Fprintf(e.Stdout, "%s\n", b.Bytes())
	}
	return 0
}

func cmdPresets(_ []string, e Env) int {
	sample, _ := preset.Sample("full")
	for _, n := range preset.Names() {
		cfg, err := app.LoadPreset(n)
		if err != nil {
			continue
		}
		mark := ""
		if n == preset.Default {
			mark = " (default)"
		}
		fmt.Fprintf(e.Stdout, "%s%s\n", n, mark)
		for _, l := range strings.Split(string(renderWith(e, cfg, sample, 0)), "\n") {
			fmt.Fprintf(e.Stdout, "  %s\n", l)
		}
	}
	return 0
}
