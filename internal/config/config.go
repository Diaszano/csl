// Package config defines the TOML schema of csl and loads it with defaults.
package config

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

type Config struct {
	Version   int        `toml:"version"`
	Theme     string     `toml:"theme"`
	ColorMode string     `toml:"color_mode"`
	TimeoutMS int        `toml:"timeout_ms"`
	Separator string     `toml:"separator"`
	Padding   int        `toml:"padding"`
	Bar       Bar        `toml:"bar"`
	Git       GitOptions `toml:"git"`
	Lines     []Line     `toml:"line"`
}

type Bar struct {
	Width  int    `toml:"width"`
	Filled string `toml:"filled"`
	Empty  string `toml:"empty"`
}

// GitOptions tune the git segment's provider.
type GitOptions struct {
	BackgroundRefresh *bool `toml:"background_refresh"` // nil means on
}

type Line struct {
	Segments []Segment `toml:"segments"`
}

// Segment is one block of a line. Only the options that apply to its Type are used.
type Segment struct {
	Type       string `toml:"type"`
	Style      string `toml:"style"`
	Format     string `toml:"format"`
	Text       string `toml:"text"`
	Icon       string `toml:"icon"`
	Link       string `toml:"link"`
	Mode       string `toml:"mode"`    // dir, output_style
	Display    string `toml:"display"` // context, rate_*: bar | pct | both | remaining
	Label      string `toml:"label"`
	Layout     string `toml:"layout"` // time
	Open       string `toml:"open"`   // group
	Close      string `toml:"close"`
	Sep        string `toml:"sep"`
	PunctStyle string `toml:"punct_style"`

	Decimals *int `toml:"decimals"`
	N        int  `toml:"n"`
	Priority int  `toml:"priority"`
	Glue     bool `toml:"glue"`

	ShowEmpty   bool              `toml:"show_empty"`
	When        *When             `toml:"when"`
	Levels      []Level           `toml:"levels"`
	ValueStyles map[string]string `toml:"value_styles"`
	Children    []Segment         `toml:"children"`
	Show        []string          `toml:"show"` // git (phase 2)
}

// When is a structured display condition; every operator set on a node must hold.
type When struct {
	Field  string   `toml:"field"` // JSON input path, e.g. "context_window.used_percentage"
	Eq     any      `toml:"eq"`
	Ne     any      `toml:"ne"`
	Gt     *float64 `toml:"gt"`
	Gte    *float64 `toml:"gte"`
	Lt     *float64 `toml:"lt"`
	Lte    *float64 `toml:"lte"`
	Exists *bool    `toml:"exists"`
	Any    []When   `toml:"any"`
	All    []When   `toml:"all"`
}

type Level struct {
	At    float64 `toml:"at"`
	Style string  `toml:"style"`
}

func defaults() Config {
	return Config{
		Theme:     "catppuccin-mocha",
		ColorMode: "auto",
		TimeoutMS: 80,
		Separator: " ",
		Bar:       Bar{Width: 10, Filled: "▰", Empty: "▱"},
	}
}

// Parse decodes a config, applying defaults. Unknown keys and versions other than 1 are errors.
func Parse(data []byte) (*Config, error) {
	cfg := defaults()
	md, err := toml.Decode(string(data), &cfg)
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	if un := md.Undecoded(); len(un) > 0 {
		keys := make([]string, len(un))
		for i, k := range un {
			keys[i] = k.String()
		}
		return nil, fmt.Errorf("config: unknown keys: %s", strings.Join(keys, ", "))
	}
	if cfg.Version != 1 {
		return nil, fmt.Errorf("config: unsupported version %d (want 1)", cfg.Version)
	}
	return &cfg, nil
}

// Path resolves the config file location: CSL_CONFIG, XDG_CONFIG_HOME, APPDATA (Windows), ~/.config.
func Path(getenv func(string) string, goos string) string {
	if p := getenv("CSL_CONFIG"); p != "" {
		return p
	}
	if x := getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "csl", "config.toml")
	}
	if goos == "windows" {
		if a := getenv("APPDATA"); a != "" {
			return filepath.Join(a, "csl", "config.toml")
		}
	}
	return filepath.Join(getenv("HOME"), ".config", "csl", "config.toml")
}
