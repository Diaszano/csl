// Package theme holds color palettes, style parsing and terminal color-depth handling.
package theme

import (
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/Diaszano/gocore/errorsx"
)

// Mode is the color depth the terminal can render.
type Mode int

const (
	ModeNone Mode = iota
	Mode16
	Mode256
	ModeTrue
)

// DetectMode resolves the color_mode setting. NO_COLOR always wins.
func DetectMode(setting string, getenv func(string) string) Mode {
	if getenv("NO_COLOR") != "" {
		return ModeNone
	}
	switch setting {
	case "none":
		return ModeNone
	case "truecolor":
		return ModeTrue
	case "256":
		return Mode256
	case "16":
		return Mode16
	}
	if ct := getenv("COLORTERM"); ct == "truecolor" || ct == "24bit" {
		return ModeTrue
	}
	if strings.Contains(getenv("TERM"), "256color") {
		return Mode256
	}
	return Mode16
}

// RequiredKeys must be defined by every theme; presets use only these names.
var RequiredKeys = []string{
	"text",
	"muted",
	"subtle",
	"red",
	"green",
	"yellow",
	"blue",
	"purple",
	"pink",
	"orange",
	"cyan",
}

func isRequiredKey(k string) bool { return slices.Contains(RequiredKeys, k) }

// Theme maps color names to "#rrggbb" or "0".."255".
type Theme struct {
	Name   string
	Colors map[string]string
}

// ParseTheme reads a flat TOML table of name = "#hex" pairs.
func ParseTheme(name string, data []byte) (*Theme, error) {
	colors := map[string]string{}
	if err := toml.Unmarshal(data, &colors); err != nil {
		return nil, errorsx.Errorf("theme %s: %w", name, err)
	}
	for _, k := range RequiredKeys {
		if _, ok := colors[k]; !ok {
			return nil, errorsx.Errorf("theme %s: missing color %q", name, k)
		}
	}
	for k, v := range colors {
		if _, ok := parseLiteral(v); !ok {
			return nil, errorsx.Errorf("theme %s: color %q has invalid value %q", name, k, v)
		}
	}
	return &Theme{Name: name, Colors: colors}, nil
}
