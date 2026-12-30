package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 15, 10, 30, 0, 0, time.Local)

var sl = StatusLine{Type: "command", Command: "/usr/local/bin/csl"}

func keys(t *testing.T, b []byte) []string {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.Token()
	var ks []string
	for dec.More() {
		k, _ := dec.Token()
		ks = append(ks, k.(string))
		var v json.RawMessage
		dec.Decode(&v)
	}
	return ks
}

func readJSON(t *testing.T, p string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	return m
}

func backups(t *testing.T, p string) []string {
	m, _ := filepath.Glob(p + ".csl-backup-*")
	return m
}

func TestPathVariants(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if got := Path(
		env(map[string]string{"HOME": "/h"}),
		false,
		"/w",
	); got != filepath.Join(
		"/h",
		".claude",
		"settings.json",
	) {
		t.Fatal(got)
	}
	if got := Path(
		env(map[string]string{"HOME": "/h", "CLAUDE_CONFIG_DIR": "/c"}),
		false,
		"/w",
	); got != filepath.Join(
		"/c",
		"settings.json",
	) {
		t.Fatal(got)
	}
	if got := Path(
		env(map[string]string{"HOME": "/h"}),
		true,
		"/w",
	); got != filepath.Join(
		"/w",
		".claude",
		"settings.json",
	) {
		t.Fatal(got)
	}
}

func TestInstallMissingFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "d", "settings.json")
	_, bk, err := Install(p, sl, now)
	if err != nil || bk != "" {
		t.Fatal(err, bk)
	}
	m := readJSON(t, p)
	if m["statusLine"].(map[string]any)["command"] != "/usr/local/bin/csl" {
		t.Fatal(m)
	}
}

func TestInstallEmptyFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(p, []byte("  \n"), 0o600)
	if _, _, err := Install(p, sl, now); err != nil {
		t.Fatal(err)
	}
	readJSON(t, p)
	if fi, _ := os.Stat(p); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode())
	}
}

func TestInstallKeepsOrderAndUnknownKeys(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(
		p,
		[]byte(`{"z":1,"a":{"b":[1,2]},"statusLine":{"type":"command","command":"old"},"m":"x"}`),
		0o644,
	)
	if _, _, err := Install(p, sl, now); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if got := strings.Join(keys(t, b), ","); got != "z,a,statusLine,m" {
		t.Fatal(got)
	}
	m := readJSON(t, p)
	if m["statusLine"].(map[string]any)["command"] != "/usr/local/bin/csl" ||
		m["a"].(map[string]any)["b"].([]any)[1] != 2.0 {
		t.Fatal(m)
	}
	if !strings.HasSuffix(string(b), "}\n") || !strings.Contains(string(b), "\n  \"z\": 1") {
		t.Fatalf("formatting: %s", b)
	}
}

func TestInstallAppendsWhenAbsent(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(p, []byte(`{"theme":"dark"}`), 0o644)
	Install(p, sl, now)
	b, _ := os.ReadFile(p)
	if got := strings.Join(keys(t, b), ","); got != "theme,statusLine" {
		t.Fatal(got)
	}
}

func TestInstallInvalidJSONChangesNothing(t *testing.T) {
	for _, bad := range []string{`{"a":`, `[1]`, `{"a":1} x`, `{"statusLine":1,"statusLine":2}`, `"s"`} {
		p := filepath.Join(t.TempDir(), "settings.json")
		os.WriteFile(p, []byte(bad), 0o644)
		if _, _, err := Install(p, sl, now); err == nil {
			t.Errorf("%q: no error", bad)
		}
		if b, _ := os.ReadFile(p); string(b) != bad {
			t.Errorf("%q: file changed to %q", bad, b)
		}
		if len(backups(t, p)) != 0 {
			t.Errorf("%q: backup written", bad)
		}
	}
}

func TestInstallBOM(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(p, []byte("\ufeff{\"a\":1}"), 0o644)
	if _, _, err := Install(p, sl, now); err != nil {
		t.Fatal(err)
	}
	if m := readJSON(t, p); m["a"] != 1.0 {
		t.Fatal(m)
	}
}

func TestInstallBackupName(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(p, []byte(`{"a":1}`), 0o644)
	_, bk, err := Install(p, sl, now)
	if err != nil || bk != p+".csl-backup-20261215-103000" {
		t.Fatal(err, bk)
	}
	if b, _ := os.ReadFile(bk); string(b) != `{"a":1}` {
		t.Fatalf("backup %q", b)
	}
}

func TestInstallOptionalFields(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	pad, ri := 0, 5
	Install(
		p,
		StatusLine{Type: "command", Command: "csl", Padding: &pad, RefreshInterval: &ri},
		now,
	)
	s := readJSON(t, p)["statusLine"].(map[string]any)
	if s["padding"] != 0.0 || s["refreshInterval"] != 5.0 {
		t.Fatal(s)
	}
}

func TestUninstallRemovesOnlyStatusLine(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(p, []byte(`{"a":1,"statusLine":{"type":"command","command":"x"},"b":2}`), 0o644)
	removed, bk, err := Uninstall(p, now)
	if err != nil || !removed || bk == "" {
		t.Fatal(removed, bk, err)
	}
	b, _ := os.ReadFile(p)
	if got := strings.Join(keys(t, b), ","); got != "a,b" {
		t.Fatal(got)
	}
}

func TestUninstallAbsentIsNoop(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(p, []byte(`{"a":1}`), 0o644)
	removed, bk, err := Uninstall(p, now)
	if err != nil || removed || bk != "" || len(backups(t, p)) != 0 {
		t.Fatal(removed, bk, err)
	}
	if removed, _, err := Uninstall(
		filepath.Join(t.TempDir(), "none.json"),
		now,
	); err != nil ||
		removed {
		t.Fatal(removed, err)
	}
}

func TestCurrent(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "settings.json")
	if v, err := Current(p); v != nil || err != nil {
		t.Fatal(v, err)
	}
	os.WriteFile(p, []byte(`{"statusLine":{"command":"x"}}`), 0o644)
	if v, err := Current(p); err != nil || string(v) != `{"command":"x"}` {
		t.Fatal(string(v), err)
	}
	os.WriteFile(p, []byte(`{`), 0o644)
	if _, err := Current(p); err == nil {
		t.Fatal("invalid json accepted")
	}
}

func TestCommandQuotingAndWindows(t *testing.T) {
	if got := Command("/usr/bin/csl", "darwin"); got != "/usr/bin/csl" {
		t.Fatal(got)
	}
	if got := Command("/Users/a b/csl", "darwin"); got != `'/Users/a b/csl'` {
		t.Fatal(got)
	}
	if got := Command(
		"/opt/it's $HOME/`x`/csl",
		"linux",
	); got != `'/opt/it'\''s $HOME/`+"`x`"+`/csl'` {
		t.Fatal(got)
	}
	for _, c := range "$`'\"()&;|<>*?#~!\\[]{}= " {
		if got := Command("/a"+string(c)+"b/csl", "linux"); !strings.HasPrefix(got, "'") {
			t.Errorf("%q not quoted: %s", c, got)
		}
	}
	if got := Command(`C:\Users\ana\bin\csl.exe`, "windows"); got != "C:/Users/ana/bin/csl.exe" {
		t.Fatal(got)
	}
	if got := Command(`C:\a&b\csl.exe`, "windows"); got != `"C:/a&b/csl.exe"` {
		t.Fatal(got)
	}
	if got := Command(
		`C:\Program Files\csl\csl.exe`,
		"windows",
	); got != `"C:/Program Files/csl/csl.exe"` {
		t.Fatal(got)
	}
}

func TestInstallFollowsSymlink(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "dotfiles", "real.json")
	os.MkdirAll(filepath.Dir(real), 0o755)
	os.WriteFile(real, []byte(`{"a":1}`), 0o644)
	p := filepath.Join(dir, "settings.json")
	if err := os.Symlink(real, p); err != nil {
		t.Skip(err)
	}
	if _, _, err := Install(p, sl, now); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(p); fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("symlink replaced by a regular file")
	}
	if readJSON(t, real)["statusLine"] == nil {
		t.Fatal("target not updated")
	}
}

func TestBackupNeverOverwritten(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(p, []byte(`{"original":true}`), 0o644)
	_, b1, _ := Install(p, sl, now)
	_, b2, _ := Uninstall(p, now)
	if b1 == b2 {
		t.Fatalf("same backup name %s", b1)
	}
	if got, _ := os.ReadFile(b1); string(got) != `{"original":true}` {
		t.Fatalf("original backup lost: %s", got)
	}
}

func TestPathUsesUserProfileWithoutHome(t *testing.T) {
	env := map[string]string{"USERPROFILE": `C:\Users\ana`}
	got := Path(func(k string) string { return env[k] }, false, "")
	if got != filepath.Join(`C:\Users\ana`, ".claude", "settings.json") {
		t.Fatal(got)
	}
}

func TestInstallUnchangedWritesNothing(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(p, []byte(`{"a":1}`), 0o644)
	if changed, bk, err := Install(p, sl, now); err != nil || !changed || bk == "" {
		t.Fatal(changed, bk, err)
	}
	if changed, bk, err := Install(p, sl, now); err != nil || changed || bk != "" {
		t.Fatal(changed, bk, err)
	}
	if n := len(backups(t, p)); n != 1 {
		t.Fatalf("%d backups", n)
	}
}
