package cli

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Diaszano/csl/internal/app"
	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/preset"
)

const (
	sharePrefix = "csl1:"
	maxDesign   = 256 << 10 // a decompressed design larger than this is refused
)

// Encode turns a TOML config into a copy-pasteable string.
func Encode(toml []byte) string {
	var b bytes.Buffer
	w, _ := flate.NewWriter(&b, flate.BestCompression)
	w.Write(toml)
	w.Close()
	return sharePrefix + base64.RawURLEncoding.EncodeToString(b.Bytes())
}

// Decode reverses Encode. Whitespace (line wraps from chat apps) is ignored.
func Decode(s string) ([]byte, error) {
	s = strings.Join(strings.Fields(s), "")
	rest, ok := strings.CutPrefix(s, sharePrefix)
	if !ok {
		return nil, errors.New("not a csl design (it must start with " + sharePrefix + ")")
	}
	raw, err := base64.RawURLEncoding.DecodeString(rest)
	if err != nil {
		return nil, fmt.Errorf("design is damaged: %v", err)
	}
	out, err := io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(raw)), maxDesign+1))
	if err != nil {
		return nil, fmt.Errorf("design is damaged: %v", err)
	}
	if len(out) > maxDesign {
		return nil, errors.New("design is too large")
	}
	return out, nil
}

func cmdExport(_ []string, e Env) int {
	data, err := os.ReadFile(config.Path(e.Getenv, e.GOOS))
	if errors.Is(err, fs.ErrNotExist) {
		data, err = preset.Config(preset.Default)
	}
	if err != nil {
		return fail(e, "%v", err)
	}
	fmt.Fprintln(e.Stdout, Encode(data))
	return 0
}

func cmdImport(args []string, e Env) int {
	fs := flags("import", e)
	force := fs.Bool("force", false, "replace the current config (kept as config.toml.bak)")
	// flag stops at the first positional argument; put flags first so "import <s> --force" works.
	var opts, rest []string
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			opts = append(opts, a)
		} else {
			rest = append(rest, a)
		}
	}
	if fs.Parse(append(opts, rest...)) != nil {
		return 2
	}
	if fs.NArg() == 0 {
		return fail(e, "usage: csl import <string> [--force]")
	}
	data, err := Decode(strings.Join(fs.Args(), ""))
	if err != nil {
		return fail(e, "%v", err)
	}
	if _, err := app.ParseConfig(data); err != nil {
		return fail(e, "design is not a valid config: %v", err)
	}
	path := config.Path(e.Getenv, e.GOOS)
	if old, err := os.ReadFile(path); err == nil {
		if !*force {
			return fail(e, "%s already exists (use --force to replace it; a .bak copy is kept)", path)
		}
		if err := os.WriteFile(path+".bak", old, 0o644); err != nil {
			return fail(e, "%v", err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fail(e, "%v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fail(e, "%v", err)
	}
	fmt.Fprintf(e.Stdout, "imported into %s\n", path)
	return 0
}
