// Package preset embeds the built-in presets and color themes. Files are parsed only when requested.
package preset

import (
	"embed"
	"io/fs"
	"slices"
	"strings"

	"github.com/Diaszano/gocore/errorsx"

	"github.com/Diaszano/csl/internal/theme"
)

//go:embed presets/*.toml themes/*.toml samples/*.json
var files embed.FS

// Default is the preset used when no config file exists.
const Default = "catppuccin-3l"

func read(dir, name string) ([]byte, error) {
	if strings.ContainsAny(name, `/\.`) {
		return nil, errorsx.Errorf("invalid %s name %q", dir, name)
	}
	ext := ".toml"
	if dir == "samples" {
		ext = ".json"
	}
	b, err := files.ReadFile(dir + "/" + name + ext)
	if err != nil {
		return nil, errorsx.Errorf("unknown %s %q", strings.TrimSuffix(dir, "s"), name)
	}
	return b, nil
}

func names(dir string) []string {
	entries, _ := fs.ReadDir(files, dir)
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, strings.TrimSuffix(strings.TrimSuffix(e.Name(), ".toml"), ".json"))
	}
	slices.Sort(out)
	return out
}

// Config returns the TOML of a built-in preset.
func Config(name string) ([]byte, error) { return read("presets", name) }

// Theme loads a built-in theme.
func Theme(name string) (*theme.Theme, error) {
	b, err := read("themes", name)
	if err != nil {
		return nil, err
	}
	return theme.ParseTheme(name, b)
}

// Sample returns an example session JSON (scenarios for preview and the builder).
func Sample(name string) ([]byte, error) { return read("samples", name) }

func SampleNames() []string { return names("samples") }
func Names() []string       { return names("presets") }
func ThemeNames() []string  { return names("themes") }
