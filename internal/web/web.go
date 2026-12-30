// Package web is what the site's builder calls: the catalog, live previews and imports.
package web

import (
	"bytes"
	"strconv"
	"strings"
	"time"

	"github.com/Diaszano/gocore/errorsx"

	"github.com/Diaszano/csl/internal/app"
	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/gitinfo"
	"github.com/Diaszano/csl/internal/input"
	"github.com/Diaszano/csl/internal/preset"
	"github.com/Diaszano/csl/internal/segment"
	"github.com/Diaszano/csl/internal/share"
	"github.com/Diaszano/csl/internal/theme"
)

// Catalog is everything built into csl that the builder offers.
type Catalog struct {
	Presets map[string]*config.Config
	Themes  map[string]map[string]string // theme name -> color key -> SGR parameters
	Samples []string
	Types   []string
	Default string
}

// Preview is a rendered design and the ways to take it home.
type Preview struct {
	ANSI, TOML, Share string
}

// NewCatalog loads the built-in presets, themes and samples.
func NewCatalog() (Catalog, error) {
	c := Catalog{
		Presets: map[string]*config.Config{},
		Themes:  map[string]map[string]string{},
		Samples: preset.SampleNames(),
		Types:   segment.Types(),
		Default: preset.Default,
	}
	for _, n := range preset.Names() {
		cfg, err := app.LoadPreset(n)
		if err != nil {
			return Catalog{}, errorsx.Wrap(err)
		}
		c.Presets[n] = cfg
	}
	for _, n := range preset.ThemeNames() {
		th, err := preset.Theme(n)
		if err != nil {
			return Catalog{}, errorsx.Wrap(err)
		}
		colors := map[string]string{}
		for _, k := range theme.RequiredKeys {
			st, err := theme.ParseStyle(k, th)
			if err != nil {
				return Catalog{}, errorsx.Wrap(err)
			}
			colors[k] = st.SGR(theme.ModeTrue)
		}
		c.Themes[n] = colors
	}
	return c, nil
}

// Render validates a design exactly as csl would and renders it with a sample session.
// width is the terminal width in columns; 0 means no truncation.
func Render(cfg *config.Config, sample string, width int, now time.Time) (Preview, error) {
	toml, err := config.Encode(cfg)
	if err != nil {
		return Preview{}, errorsx.Wrap(err)
	}
	parsed, err := app.ParseConfig(toml)
	if err != nil {
		return Preview{}, errorsx.Wrap(err)
	}
	data, err := preset.Sample(sample)
	if err != nil {
		return Preview{}, errorsx.Wrap(err)
	}
	env := func(k string) string {
		switch k {
		case "COLORTERM":
			return "truecolor"
		case "COLUMNS":
			return strconv.Itoa(width)
		case "HOME":
			return "/tmp/csl-sample"
		case "USER":
			return "you"
		}
		return ""
	}
	// The browser has no repository, so the git segment shows a made-up one.
	var git *gitinfo.Status
	if sample != "no-git" {
		git = &gitinfo.Status{
			Branch: "main", Known: true, Dirty: true,
			Ahead: 2, Behind: 1, Staged: 1, Modified: 3, Untracked: 2, Stash: 1,
		}
	}
	ansi := app.RenderStatus(parsed, input.Decode(bytes.NewReader(data)), env, now, git)
	return Preview{ANSI: string(ansi), TOML: string(toml), Share: share.Encode(toml)}, nil
}

// Import reads a design from a share string or from the TOML of a config file.
func Import(text string) (*config.Config, error) {
	data := []byte(text)
	if strings.HasPrefix(strings.TrimSpace(text), "csl") {
		var err error
		if data, err = share.Decode(text); err != nil {
			return nil, errorsx.Wrap(err)
		}
	}
	cfg, err := app.ParseConfig(data)
	return cfg, errorsx.Wrap(err)
}
