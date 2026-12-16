// Command csl renders the Claude Code status line from the session JSON on stdin.
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Diaszano/csl/internal/app"
	"github.com/Diaszano/csl/internal/cache"
	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/gitinfo"
	"github.com/Diaszano/csl/internal/input"
	"github.com/Diaszano/csl/internal/preset"
	"github.com/Diaszano/csl/internal/segment"
)

func main() {
	// Internal: the detached git refresher started by a render that timed out.
	if len(os.Args) == 3 && os.Args[1] == "__git-refresh" {
		gitinfo.Refresh(os.Args[2], cache.Dir(os.Getenv), time.Now)
		return
	}
	fi, err := os.Stdin.Stat()
	isTTY := err == nil && fi.Mode()&os.ModeCharDevice != 0
	os.Exit(run(os.Stdin, isTTY, os.Stdout, os.Stderr, os.Getenv, time.Now()))
}

// run always returns 0: Claude Code shows nothing for a non-zero exit, and a broken
// config must never blank the bar. Problems go to stderr only with CSL_DEBUG=1.
func run(stdin io.Reader, stdinIsTTY bool, stdout, stderr io.Writer, getenv func(string) string, now time.Time) (code int) {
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
				cfgErr = fmt.Errorf("panic: %v", r)
			}
		}()
		t := time.Now()
		cfg, cfgErr = loadConfig(getenv)
		cfgDur = time.Since(t)
	}()
	wg.Wait()

	if session == nil {
		session = input.Decode(strings.NewReader(""))
	}
	if cfgErr != nil {
		logf("config: %v (using preset %s)", cfgErr, preset.Default)
		cfg, _ = loadDefault()
	}
	t := time.Now()
	out := app.Render(cfg, session, getenv, now)
	logf("decode=%s config=%s render=%s", inDur, cfgDur, time.Since(t))
	stdout.Write(out)
	return 0
}

func loadDefault() (*config.Config, error) {
	b, err := preset.Config(preset.Default)
	if err != nil {
		return nil, err
	}
	return config.Parse(b)
}

// loadConfig reads the user's file; a missing file means "use the default preset".
func loadConfig(getenv func(string) string) (*config.Config, error) {
	data, err := os.ReadFile(config.Path(getenv, runtime.GOOS))
	if errors.Is(err, fs.ErrNotExist) {
		return loadDefault()
	}
	if err != nil {
		return nil, err
	}
	cfg, err := config.Parse(data)
	if err != nil {
		return nil, err
	}
	if err := segment.Validate(cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}
