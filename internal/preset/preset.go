// Package preset embeds the built-in presets and color themes. Files are parsed only when requested.
package preset

import (
	"embed"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/Diaszano/csl/internal/theme"
)

//go:embed presets/*.toml themes/*.toml
var files embed.FS

// Default is the preset used when no config file exists.
const Default = "catppuccin-3l"

func read(dir, name string) ([]byte, error) {
	if strings.ContainsAny(name, `/\.`) {
		return nil, fmt.Errorf("invalid %s name %q", dir, name)
	}
	b, err := files.ReadFile(dir + "/" + name + ".toml")
	if err != nil {
		return nil, fmt.Errorf("unknown %s %q", strings.TrimSuffix(dir, "s"), name)
	}
	return b, nil
}

func names(dir string) []string {
	entries, _ := fs.ReadDir(files, dir)
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, strings.TrimSuffix(e.Name(), ".toml"))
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

func Names() []string      { return names("presets") }
func ThemeNames() []string { return names("themes") }
