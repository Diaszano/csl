// Package app wires config, input and segments into the final status line bytes.
package app

import (
	"bytes"
	"strconv"
	"time"

	"github.com/Diaszano/gocore/ptr"

	"github.com/Diaszano/csl/internal/cache"
	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/gitinfo"
	"github.com/Diaszano/csl/internal/input"
	"github.com/Diaszano/csl/internal/preset"
	"github.com/Diaszano/csl/internal/render"
	"github.com/Diaszano/csl/internal/segment"
	"github.com/Diaszano/csl/internal/theme"
)

// Spawn starts the detached git refresher; tests replace it.
var Spawn = gitinfo.Spawn

// gitTTL is how long a computed git status is reused without checking the repo again.
const gitTTL = 5 * time.Second

func usesGit(cfg *config.Config) bool {
	var walk func([]config.Segment) bool
	walk = func(segs []config.Segment) bool {
		for i := range segs {
			if segs[i].Type == "git" || walk(segs[i].Children) {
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

func fetchGit(
	cfg *config.Config,
	in *input.Session,
	env func(string) string,
	now time.Time,
) *gitinfo.Status {
	dir, ok := in.Str("workspace.current_dir")
	if !ok {
		dir, _ = in.Str("cwd")
	}
	cdir := cache.Dir(env)
	st, ok := gitinfo.Fetch(dir, gitinfo.Options{
		CacheDir:   cdir,
		Timeout:    time.Duration(max(cfg.TimeoutMS, 1)) * time.Millisecond,
		TTL:        gitTTL,
		Background: ptr.ValueOr(cfg.Git.BackgroundRefresh, true),
		Spawn:      Spawn,
		Now:        now,
	})
	if !ok {
		return nil
	}
	cache.Prune(cdir, now)
	return &st
}

// Render builds the status line: one output line per config line that has something
// to show, joined by "\n" with no trailing newline.
func Render(cfg *config.Config, in *input.Session, env func(string) string, now time.Time) []byte {
	var git *gitinfo.Status
	if usesGit(cfg) {
		git = fetchGit(cfg, in, env, now)
	}
	return RenderStatus(cfg, in, env, now, git)
}

// RenderStatus is Render with the git status already known, for previews without a repository.
func RenderStatus(
	cfg *config.Config,
	in *input.Session,
	env func(string) string,
	now time.Time,
	git *gitinfo.Status,
) []byte {
	th, err := preset.Theme(cfg.Theme)
	if err != nil {
		th, _ = preset.Theme("catppuccin-mocha")
	}
	mode := theme.DetectMode(cfg.ColorMode, env)
	c := &segment.Context{In: in, Theme: th, Bar: cfg.Bar, Now: now, Env: env, Git: git}

	width := 0 // 0 = no truncation (COLUMNS unknown)
	if cols, err := strconv.Atoi(env("COLUMNS")); err == nil && cols > 0 {
		width = max(cols-4-2*cfg.Padding, 1)
	}

	var out bytes.Buffer
	lines := 0
	for _, l := range cfg.Lines {
		var items []render.Item
		decorOnly := true
		for i := range l.Segments {
			it, ok := segment.Render(c, &l.Segments[i])
			if !ok {
				continue
			}
			items = append(items, it)
			decorOnly = decorOnly && it.Decor
		}
		if decorOnly { // nothing, or only decoration such as the "▸" prefix
			continue
		}
		if lines > 0 {
			out.WriteByte('\n')
		}
		render.Write(&out, render.Fit(items, cfg.Separator, width), cfg.Separator, mode)
		lines++
	}
	return out.Bytes()
}
