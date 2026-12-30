// Package config defines the TOML schema of csl and loads it with defaults.
package config

import (
	"bytes"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/Diaszano/gocore/errorsx"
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
	BackgroundRefresh *bool `toml:"background_refresh,omitempty"` // nil means on
}

type Line struct {
	Segments []Segment `toml:"segments,omitempty"`
}

// Segment is one block of a line. Only the options that apply to its Type are used.
type Segment struct {
	Type       string `toml:"type,omitempty"`
	Style      string `toml:"style,omitempty"`
	Format     string `toml:"format,omitempty"`
	Text       string `toml:"text,omitempty"`
	Icon       string `toml:"icon,omitempty"`
	Link       string `toml:"link,omitempty"`
	Mode       string `toml:"mode,omitempty"`    // dir, output_style, host
	Display    string `toml:"display,omitempty"` // context, rate_*: bar | pct | both | remaining
	Label      string `toml:"label,omitempty"`
	Layout     string `toml:"layout,omitempty"` // time
	Open       string `toml:"open,omitempty"`   // group
	Close      string `toml:"close,omitempty"`
	Sep        string `toml:"sep,omitempty"`
	PunctStyle string `toml:"punct_style,omitempty"`

	Decimals *int `toml:"decimals,omitempty"`
	Interval *int `toml:"interval,omitempty"` // rotator: seconds per child (default 5)
	N        int  `toml:"n,omitzero"`
	Priority int  `toml:"priority,omitzero"`
	Glue     bool `toml:"glue,omitempty"`

	ShowEmpty   bool              `toml:"show_empty,omitempty"`
	When        *When             `toml:"when,omitempty"`
	Levels      []Level           `toml:"levels,omitempty"`
	ValueStyles map[string]string `toml:"value_styles,omitempty"`
	Children    []Segment         `toml:"children,omitempty"`
	Show        []string          `toml:"show,omitempty"` // git (phase 2)
}

// When is a structured display condition; every operator set on a node must hold.
type When struct {
	Field  string   `toml:"field,omitempty"` // JSON input path, e.g. "context_window.used_percentage"
	Eq     any      `toml:"eq,omitempty"`
	Ne     any      `toml:"ne,omitempty"`
	Gt     *float64 `toml:"gt,omitempty"`
	Gte    *float64 `toml:"gte,omitempty"`
	Lt     *float64 `toml:"lt,omitempty"`
	Lte    *float64 `toml:"lte,omitempty"`
	Exists *bool    `toml:"exists,omitempty"`
	Any    []When   `toml:"any,omitempty"`
	All    []When   `toml:"all,omitempty"`
}

type Level struct {
	At    float64 `toml:"at,omitzero"`
	Style string  `toml:"style,omitempty"`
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
		return nil, errorsx.Errorf("config: %w", err)
	}
	if un := md.Undecoded(); len(un) > 0 {
		keys := make([]string, len(un))
		for i, k := range un {
			keys[i] = k.String()
		}
		return nil, errorsx.Errorf("config: unknown keys: %s", strings.Join(keys, ", "))
	}
	if cfg.Version != 1 {
		return nil, errorsx.Errorf("config: unsupported version %d (want 1)", cfg.Version)
	}
	return &cfg, nil
}

// Encode writes a config back as TOML (comments of the original file are not kept).
func Encode(c *Config) ([]byte, error) {
	var b bytes.Buffer
	enc := toml.NewEncoder(&b)
	enc.Indent = "  "
	if err := enc.Encode(c); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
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
	h := getenv("HOME")
	if h == "" {
		h = getenv("USERPROFILE") // Windows shells usually leave HOME unset
	}
	return filepath.Join(h, ".config", "csl", "config.toml")
}
