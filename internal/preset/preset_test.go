package preset

import (
	"slices"
	"testing"

	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/segment"
)

func TestAllPresetsAndThemesLoad(t *testing.T) {
	if !slices.Contains(Names(), Default) {
		t.Fatalf("default preset %q missing from %v", Default, Names())
	}
	for _, n := range Names() {
		b, err := Config(n)
		if err != nil {
			t.Fatal(n, err)
		}
		c, err := config.Parse(b)
		if err != nil {
			t.Fatal(n, err)
		}
		if err := segment.Validate(c); err != nil {
			t.Fatal(n, err)
		}
		if _, err := Theme(c.Theme); err != nil {
			t.Fatal(n, "theme", c.Theme, err)
		}
	}
	for _, want := range []string{"catppuccin-mocha", "catppuccin-latte", "nord", "dracula", "gruvbox", "tokyo-night", "ansi"} {
		if !slices.Contains(ThemeNames(), want) {
			t.Errorf("theme %s missing", want)
		}
	}
	for _, n := range ThemeNames() {
		if _, err := Theme(n); err != nil {
			t.Fatal(n, err)
		}
	}
}

func TestUnknownNames(t *testing.T) {
	if _, err := Config("nope"); err == nil {
		t.Fatal("unknown preset must error")
	}
	if _, err := Theme("../presets/minimal"); err == nil {
		t.Fatal("path traversal must error")
	}
}
