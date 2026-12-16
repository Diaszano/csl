package cli

import (
	"errors"
	"io/fs"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/Diaszano/csl/internal/app"
	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/preset"
	"github.com/Diaszano/csl/internal/tui"
)

func cmdEdit(args []string, e Env) int {
	fl := flags("edit", e)
	path := fl.String("config", config.Path(e.Getenv, e.GOOS), "config file to edit")
	if fl.Parse(args) != nil {
		return 2
	}
	f, ok := e.Stdin.(*os.File)
	if !ok {
		return fail(e, "csl edit needs a terminal")
	}
	if fi, err := f.Stat(); err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		return fail(e, "csl edit needs a terminal")
	}

	status := ""
	data, err := os.ReadFile(*path)
	var cfg *config.Config
	switch {
	case errors.Is(err, fs.ErrNotExist):
		cfg, err = app.LoadPreset(preset.Default)
		status = "no config yet: starting from preset " + preset.Default + " (ctrl+s creates " + *path + ")"
	case err == nil:
		if cfg, err = app.ParseConfig(data); err != nil {
			status = "your config is invalid (" + err.Error() + "); editing preset " + preset.Default + " instead"
			cfg, err = app.LoadPreset(preset.Default)
		}
	}
	if err != nil {
		return fail(e, "%v", err)
	}
	m := tui.New(cfg, *path, e.Getenv).WithStatus(status)
	if _, err := tea.NewProgram(m, tea.WithInput(f), tea.WithOutput(e.Stdout)).Run(); err != nil {
		return fail(e, "%v", err)
	}
	return 0
}
