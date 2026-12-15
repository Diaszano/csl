// Package app wires config, input and segments into the final status line bytes.
package app

import (
	"bytes"
	"strconv"
	"time"

	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/input"
	"github.com/Diaszano/csl/internal/preset"
	"github.com/Diaszano/csl/internal/render"
	"github.com/Diaszano/csl/internal/segment"
	"github.com/Diaszano/csl/internal/theme"
)

// Render builds the status line: one output line per config line that has something
// to show, joined by "\n" with no trailing newline.
func Render(cfg *config.Config, in *input.Session, env func(string) string, now time.Time) []byte {
	th, err := preset.Theme(cfg.Theme)
	if err != nil {
		th, _ = preset.Theme("catppuccin-mocha")
	}
	mode := theme.DetectMode(cfg.ColorMode, env)
	c := &segment.Context{In: in, Theme: th, Bar: cfg.Bar, Now: now, Env: env}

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
