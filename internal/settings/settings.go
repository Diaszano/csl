// Package settings edits the statusLine key of Claude Code's settings.json, keeping every
// other key, in its original order, untouched.
package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Diaszano/gocore/errorsx"
)

const key = "statusLine"

// StatusLine is the value csl writes.
type StatusLine struct {
	Type            string `json:"type"`
	Command         string `json:"command"`
	Padding         *int   `json:"padding,omitempty"`
	RefreshInterval *int   `json:"refreshInterval,omitempty"`
}

// Path is ./.claude/settings.json for a project, else CLAUDE_CONFIG_DIR or ~/.claude.
func Path(getenv func(string) string, project bool, cwd string) string {
	if project {
		return filepath.Join(cwd, ".claude", "settings.json")
	}
	if d := getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return filepath.Join(d, "settings.json")
	}
	return filepath.Join(home(getenv), ".claude", "settings.json")
}

// home is HOME, or USERPROFILE where HOME is unset (Windows shells).
func home(getenv func(string) string) string {
	if h := getenv("HOME"); h != "" {
		return h
	}
	return getenv("USERPROFILE")
}

// Command is how settings.json should name the binary. Claude Code runs it through a
// shell, so anything but a plain path is quoted: single quotes for a POSIX shell,
// forward slashes and double quotes on Windows.
func Command(exe, goos string) string {
	if goos == "windows" {
		exe = strings.ReplaceAll(exe, `\`, "/")
	}
	plain := strings.IndexFunc(exe, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') &&
			!strings.ContainsRune("/._-+:@%,", r)
	}) < 0
	switch {
	case plain:
		return exe
	case goos == "windows":
		return `"` + exe + `"`
	}
	return "'" + strings.ReplaceAll(exe, "'", `'\''`) + "'"
}

type pair struct {
	k string
	v json.RawMessage
}

// parse reads the top-level object as ordered pairs. Empty input is an empty object.
func parse(b []byte) ([]pair, error) {
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	if len(bytes.TrimSpace(b)) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, errorsx.New("top level is not a JSON object")
	}
	var out []pair
	seen := false
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, err
		}
		k := t.(string)
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		if k == key {
			if seen {
				return nil, errorsx.Errorf("duplicate %q key", key)
			}
			seen = true
		}
		out = append(out, pair{k, v})
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errorsx.New("unexpected data after the JSON object")
	}
	return out, nil
}

// load returns the pairs, the raw bytes, the file mode and whether the file existed.
func load(path string) ([]pair, []byte, fs.FileMode, bool, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, 0o644, false, nil
	}
	if err != nil {
		return nil, nil, 0, false, err
	}
	mode := fs.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	pairs, err := parse(b)
	if err != nil {
		return nil, nil, 0, false, errorsx.Errorf(
			"%s is not valid JSON (%v); nothing was changed",
			path,
			err,
		)
	}
	return pairs, b, mode, true, nil
}

// Current is the statusLine value, or nil when the file or the key is absent.
func Current(path string) (json.RawMessage, error) {
	pairs, _, _, _, err := load(path)
	for _, p := range pairs {
		if p.k == key {
			return p.v, err
		}
	}
	return nil, err
}

// Install sets statusLine (in place, or appended) and returns the backup path, if the file
// existed. changed is false (and nothing is written) when the file already has this content.
func Install(path string, sl StatusLine, now time.Time) (changed bool, backup string, err error) {
	pairs, orig, mode, existed, err := load(path)
	if err != nil {
		return false, "", err
	}
	v, err := marshal(sl)
	if err != nil {
		return false, "", err
	}
	i := index(pairs)
	if i < 0 {
		pairs = append(pairs, pair{key, v})
	} else {
		pairs[i].v = v
	}
	return save(path, pairs, orig, mode, existed, now)
}

// Uninstall removes statusLine; removed is false (and nothing is written) when it was absent.
func Uninstall(path string, now time.Time) (removed bool, backup string, err error) {
	pairs, orig, mode, existed, err := load(path)
	if err != nil {
		return false, "", err
	}
	i := index(pairs)
	if i < 0 {
		return false, "", nil
	}
	pairs = append(pairs[:i], pairs[i+1:]...)
	_, backup, err = save(path, pairs, orig, mode, existed, now)
	return err == nil, backup, err
}

func index(pairs []pair) int {
	for i, p := range pairs {
		if p.k == key {
			return i
		}
	}
	return -1
}

func marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(b.Bytes()), nil
}

// WriteBackup never overwrites an older backup: when name is taken it tries name-1, name-2...
// and returns the path it wrote.
func WriteBackup(name string, data []byte, mode fs.FileMode) (string, error) {
	for i := 0; ; i++ {
		p := name
		if i > 0 {
			p = fmt.Sprintf("%s-%d", name, i)
		}
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if errors.Is(err, fs.ErrExist) && i < 100 {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(data)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		return p, err
	}
}

func save(
	path string,
	pairs []pair,
	orig []byte,
	mode fs.FileMode,
	existed bool,
	now time.Time,
) (changed bool, backup string, err error) {
	var raw bytes.Buffer
	raw.WriteByte('{')
	for i, p := range pairs {
		if i > 0 {
			raw.WriteByte(',')
		}
		k, _ := marshal(p.k)
		raw.Write(k)
		raw.WriteByte(':')
		raw.Write(p.v)
	}
	raw.WriteByte('}')
	var out bytes.Buffer
	if err := json.Indent(&out, raw.Bytes(), "", "  "); err != nil {
		return false, "", err
	}
	out.WriteByte('\n')
	if existed && bytes.Equal(out.Bytes(), orig) {
		return false, "", nil
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, "", err
	}
	if existed {
		if backup, err = WriteBackup(
			path+".csl-backup-"+now.Format("20060102-150405"),
			orig,
			mode,
		); err != nil {
			return false, "", err
		}
	}
	err = WriteAtomic(path, out.Bytes(), mode)
	return err == nil, backup, err
}

// WriteAtomic replaces path through a synced temp file in the same directory and a rename,
// so a crash never leaves a truncated file.
func WriteAtomic(path string, data []byte, mode fs.FileMode) error {
	// Write through a symlink (dotfiles managers): replace the target, keep the link.
	target := path
	if r, err := filepath.EvalSymlinks(path); err == nil {
		target = r
	}
	f, err := os.CreateTemp(filepath.Dir(target), filepath.Base(target)+".*.tmp")
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	if werr == nil {
		werr = f.Sync()
	}
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(f.Name(), mode)
	}
	if werr == nil {
		werr = os.Rename(f.Name(), target)
	}
	if werr != nil {
		os.Remove(f.Name())
	}
	return werr
}
