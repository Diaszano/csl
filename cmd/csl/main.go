// Command csl renders the Claude Code status line from the session JSON on stdin.
package main

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Diaszano/gocore/errorsx"

	"github.com/Diaszano/csl/internal/app"
	"github.com/Diaszano/csl/internal/cache"
	"github.com/Diaszano/csl/internal/cli"
	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/gitinfo"
	"github.com/Diaszano/csl/internal/input"
	"github.com/Diaszano/csl/internal/preset"
)

func main() {
	// Internal: the detached git refresher started by a render that timed out.
	if len(os.Args) == 3 && os.Args[1] == "__git-refresh" {
		gitinfo.Refresh(os.Args[2], cache.Dir(os.Getenv), time.Now)
		return
	}
	if len(os.Args) > 1 {
		exe, _ := os.Executable()
		cwd, _ := os.Getwd()
		os.Exit(cli.Main(os.Args[1:], cli.Env{
			Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Getenv: os.Getenv,
			Now: time.Now(), Exe: exe, GOOS: runtime.GOOS, Cwd: cwd,
		}))
	}
	fi, err := os.Stdin.Stat()
	isTTY := err == nil && fi.Mode()&os.ModeCharDevice != 0
	os.Exit(run(os.Stdin, isTTY, os.Stdout, os.Stderr, os.Getenv, time.Now()))
}

// run always returns 0: Claude Code shows nothing for a non-zero exit, and a broken
// config must never blank the bar. Problems go to stderr only with CSL_DEBUG=1.
func run(
	stdin io.Reader,
	stdinIsTTY bool,
	stdout, stderr io.Writer,
	getenv func(string) string,
	now time.Time,
) (code int) {
	defer func() {
		if r := recover(); r != nil {
			code = 0
		}
	}()
	if stdinIsTTY {
		fmt.Fprintf(stdout, "csl: status line for Claude Code\n"+
			"Set it in ~/.claude/settings.json: \"statusLine\": {\"type\": \"command\", \"command\": \"csl\"}\n"+
			"Config: %s\n", config.Path(getenv, runtime.GOOS))
		return 0
	}
	debug := getenv("CSL_DEBUG") == "1"
	logf := func(format string, a ...any) {
		if debug {
			fmt.Fprintf(stderr, "csl: "+format+"\n", a...)
		}
	}

	var (
		wg            sync.WaitGroup
		session       *input.Session
		cfg           *config.Config
		inDur, cfgDur time.Duration
		cfgErr        error
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		defer func() {
			if r := recover(); r != nil {
				logf("input: panic: %v", r)
			}
		}()
		t := time.Now()
		session = input.Decode(stdin)
		inDur = time.Since(t)
	}()
	go func() {
		defer wg.Done()
		defer func() {
			if r := recover(); r != nil {
				cfgErr = errorsx.Errorf("panic: %v", r)
			}
		}()
		t := time.Now()
		cfg, cfgErr = app.LoadConfig(getenv, runtime.GOOS)
		cfgDur = time.Since(t)
	}()
	wg.Wait()

	if session == nil {
		session = input.Decode(strings.NewReader(""))
	}
	if cfgErr != nil {
		logf("config: %v (using preset %s)", cfgErr, preset.Default)
		cfg, _ = app.LoadPreset(preset.Default)
	}
	t := time.Now()
	out := app.Render(cfg, session, getenv, now)
	logf("decode=%s config=%s render=%s", inDur, cfgDur, time.Since(t))
	stdout.Write(out)
	return 0
}
