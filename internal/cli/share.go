package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/Diaszano/csl/internal/app"
	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/preset"
	"github.com/Diaszano/csl/internal/settings"
	"github.com/Diaszano/csl/internal/share"
)

func cmdExport(_ []string, e Env) int {
	data, err := os.ReadFile(config.Path(e.Getenv, e.GOOS))
	if errors.Is(err, fs.ErrNotExist) {
		data, err = preset.Config(preset.Default)
	}
	if err != nil {
		return fail(e, "%v", err)
	}
	fmt.Fprintln(e.Stdout, share.Encode(data))
	return 0
}

func cmdImport(args []string, e Env) int {
	fl := flags("import", e)
	force := fl.Bool("force", false, "replace the current config (kept as config.toml.bak)")
	// flag stops at the first positional argument; put flags first so "import <s> --force" works.
	var opts, rest []string
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			opts = append(opts, a)
		} else {
			rest = append(rest, a)
		}
	}
	if fl.Parse(append(opts, rest...)) != nil {
		return 2
	}
	if fl.NArg() == 0 {
		return fail(e, "usage: csl import <string> [--force]")
	}
	data, err := share.Decode(strings.Join(fl.Args(), ""))
	if err != nil {
		return fail(e, "%v", err)
	}
	if _, err := app.ParseConfig(data); err != nil {
		return fail(e, "design is not a valid config: %v", err)
	}
	path := config.Path(e.Getenv, e.GOOS)
	backup := ""
	if old, err := os.ReadFile(path); err == nil {
		if !*force {
			return fail(
				e,
				"%s already exists (use --force to replace it; a .bak copy is kept)",
				path,
			)
		}
		mode := fs.FileMode(0o644)
		if fi, err := os.Stat(path); err == nil {
			mode = fi.Mode().Perm()
		}
		if backup, err = settings.WriteBackup(path+".bak", old, mode); err != nil {
			return fail(e, "%v", err)
		}
	}
	if err := writeFile(path, data); err != nil {
		return fail(e, "%v", err)
	}
	fmt.Fprintf(e.Stdout, "imported into %s\n", path)
	if backup != "" {
		fmt.Fprintf(e.Stdout, "backup: %s\n", backup)
	}
	return 0
}
