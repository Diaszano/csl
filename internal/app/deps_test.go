package app

import (
	"os/exec"
	"strings"
	"testing"
)

// The render path must not link the TUI: its package init would slow every render.
func TestRenderPathHasNoTUIDeps(t *testing.T) {
	if testing.Short() {
		t.Skip() //nolint:silent-skip
	}
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "charmbracelet") ||
		strings.Contains(string(out), "charm.land") {
		t.Fatal("internal/app depends on charmbracelet packages")
	}
}
