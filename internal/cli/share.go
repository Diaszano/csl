package cli

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/Diaszano/csl/internal/app"
	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/preset"
	"github.com/Diaszano/csl/internal/settings"
)

const (
	sharePrefix  = "csl2:"   // base64url of: CRC-32 (IEEE, big endian) of the TOML, then its DEFLATE stream
	legacyPrefix = "csl1:"   // the DEFLATE stream alone, no integrity check
	maxDesign    = 256 << 10 // a decompressed design larger than this is refused
)

var errDamaged = errors.New("the string is damaged or incomplete (copy the whole design again)")

// Encode turns a TOML config into a copy-pasteable string.
func Encode(toml []byte) string {
	b := bytes.NewBuffer(binary.BigEndian.AppendUint32(nil, crc32.ChecksumIEEE(toml)))
	w, _ := flate.NewWriter(b, flate.BestCompression)
	w.Write(toml)
	w.Close()
	return sharePrefix + base64.RawURLEncoding.EncodeToString(b.Bytes())
}

// Decode reverses Encode and still reads csl1 strings. Whitespace (line wraps from chat apps) is ignored.
func Decode(s string) ([]byte, error) {
	s = strings.Join(strings.Fields(s), "")
	rest, checked := strings.CutPrefix(s, sharePrefix)
	if !checked {
		var ok bool
		if rest, ok = strings.CutPrefix(s, legacyPrefix); !ok {
			return nil, errors.New("not a csl design (it must start with " + sharePrefix + ")")
		}
	}
	raw, err := base64.RawURLEncoding.DecodeString(rest)
	if err != nil || checked && len(raw) < 4 {
		return nil, errDamaged
	}
	var sum uint32
	if checked {
		sum, raw = binary.BigEndian.Uint32(raw), raw[4:]
	}
	out, err := io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(raw)), maxDesign+1))
	if len(out) > maxDesign {
		return nil, errors.New("design is too large")
	}
	if err != nil || checked && crc32.ChecksumIEEE(out) != sum {
		return nil, errDamaged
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
	data, err := Decode(strings.Join(fl.Args(), ""))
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
			return fail(e, "%s already exists (use --force to replace it; a .bak copy is kept)", path)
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
