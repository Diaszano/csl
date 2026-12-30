package cli

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Diaszano/csl/internal/preset"
	"github.com/Diaszano/csl/internal/share"
)

func TestEncodeDecodeRoundTrip(t *testing.T) {
	src, _ := preset.Config("powerline")
	s := share.Encode(src)
	if !strings.HasPrefix(s, "csl2:") || strings.ContainsAny(s, "+/= \n") {
		t.Fatal(s)
	}
	got, err := share.Decode("  " + s[:10] + "\n" + s[10:] + " ")
	if err != nil || !bytes.Equal(got, src) {
		t.Fatal(err, string(got))
	}
}

func TestDecodeRejects(t *testing.T) {
	good := share.Encode([]byte("version = 1\n"))
	for _, bad := range []string{"", "abc", "csl1:!!!", "csl2:!!!", "csl2:", "csl2:AAA", "csl3:" + good[5:], good[:len(good)-4]} {
		if _, err := share.Decode(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestDecodeBomb(t *testing.T) {
	var b bytes.Buffer
	w, _ := flate.NewWriter(&b, flate.BestCompression)
	w.Write(make([]byte, 1<<20))
	w.Close()
	if _, err := share.Decode(
		"csl1:" + base64.RawURLEncoding.EncodeToString(b.Bytes()),
	); err == nil {
		t.Fatal("1 MiB design accepted")
	}
}

func TestImportValidates(t *testing.T) {
	te := newEnv(t)
	s := share.Encode([]byte("version = 1\n[[line]]\nsegments = [ { type = \"nope\" } ]\n"))
	if code := Main(
		[]string{"import", s},
		te.Env,
	); code != 1 ||
		!strings.Contains(te.err.String(), "nope") {
		t.Fatal(code, te.err.String())
	}
	if fileExists(te.configPath()) {
		t.Fatal("invalid design written")
	}
}

func TestImportRefusesThenForceBackup(t *testing.T) {
	te := newEnv(t)
	Main([]string{"init"}, te.Env)
	old, _ := os.ReadFile(te.configPath())
	min, _ := preset.Config("minimal")
	s := share.Encode(min)
	if code := Main([]string{"import", s}, te.Env); code != 1 {
		t.Fatal(code)
	}
	if code := Main([]string{"import", "--force", s}, te.Env); code != 0 {
		t.Fatal(code, te.err.String())
	}
	if got, _ := os.ReadFile(te.configPath()); !bytes.Equal(got, min) {
		t.Fatal("not imported")
	}
	if bak, _ := os.ReadFile(te.configPath() + ".bak"); !bytes.Equal(bak, old) {
		t.Fatal("no backup")
	}
}

func TestExportImportCLI(t *testing.T) {
	a := newEnv(t)
	Main([]string{"init", "--preset", "compact"}, a.Env)
	a.out.Reset()
	if code := Main([]string{"export"}, a.Env); code != 0 {
		t.Fatal(code)
	}
	b := newEnv(t)
	if code := Main([]string{"import", strings.TrimSpace(a.out.String())}, b.Env); code != 0 {
		t.Fatal(code, b.err.String())
	}
	x, _ := os.ReadFile(a.configPath())
	y, _ := os.ReadFile(b.configPath())
	if !bytes.Equal(x, y) {
		t.Fatal("round trip differs")
	}
}

func TestExportWithoutConfigUsesDefault(t *testing.T) {
	te := newEnv(t)
	Main([]string{"export"}, te.Env)
	got, err := share.Decode(te.out.String())
	want, _ := preset.Config(preset.Default)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatal(err)
	}
}

func TestImportFlagAfterString(t *testing.T) {
	te := newEnv(t)
	Main([]string{"init"}, te.Env)
	min, _ := preset.Config("minimal")
	if code := Main([]string{"import", share.Encode(min), "--force"}, te.Env); code != 0 {
		t.Fatal(code, te.err.String())
	}
	if got, _ := os.ReadFile(te.configPath()); !bytes.Equal(got, min) {
		t.Fatal("not imported")
	}
}

func TestImportForceKeepsOlderBackupAndMode(t *testing.T) {
	te := newEnv(t)
	Main([]string{"init"}, te.Env)
	os.Chmod(te.configPath(), 0o600)
	first, _ := os.ReadFile(te.configPath())
	min, _ := preset.Config("minimal")
	compact, _ := preset.Config("compact")
	if code := Main([]string{"import", "--force", share.Encode(min)}, te.Env); code != 0 {
		t.Fatal(code, te.err.String())
	}
	te.out.Reset()
	if code := Main([]string{"import", "--force", share.Encode(compact)}, te.Env); code != 0 {
		t.Fatal(code, te.err.String())
	}
	if bak, _ := os.ReadFile(te.configPath() + ".bak"); !bytes.Equal(bak, first) {
		t.Fatal("first backup overwritten")
	}
	if bak, _ := os.ReadFile(te.configPath() + ".bak-1"); !bytes.Equal(bak, min) {
		t.Fatal("second backup missing")
	}
	if !strings.Contains(te.out.String(), te.configPath()+".bak-1") {
		t.Fatalf("backup not named: %q", te.out.String())
	}
	if runtime.GOOS == "windows" {
		return // no permission bits to keep
	}
	for _, p := range []string{te.configPath(), te.configPath() + ".bak", te.configPath() + ".bak-1"} {
		if fi, err := os.Stat(p); err != nil || fi.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v %v", p, fi.Mode().Perm(), err)
		}
	}
}

// A write in place would truncate the inode a hard link still points at.
func TestConfigWritesAreAtomic(t *testing.T) {
	for _, args := range [][]string{{"init", "--force"}, {"import", "--force", share.Encode([]byte("version = 1\n"))}} {
		te := newEnv(t)
		Main([]string{"init", "--preset", "minimal"}, te.Env)
		old, _ := os.ReadFile(te.configPath())
		link := te.configPath() + ".link"
		if err := os.Link(te.configPath(), link); err != nil {
			t.Skip(err)
		}
		if code := Main(args, te.Env); code != 0 {
			t.Fatal(args, te.err.String())
		}
		if got, _ := os.ReadFile(link); !bytes.Equal(got, old) {
			t.Errorf("%v wrote in place", args[0])
		}
		if got, _ := os.ReadFile(te.configPath()); bytes.Equal(got, old) {
			t.Errorf("%v did not write", args[0])
		}
		if m, _ := filepath.Glob(
			filepath.Join(filepath.Dir(te.configPath()), "*.tmp"),
		); len(
			m,
		) > 0 {
			t.Errorf("temp files left: %v", m)
		}
	}
}

func deflated(b []byte) []byte {
	var out bytes.Buffer
	w, _ := flate.NewWriter(&out, flate.BestCompression)
	w.Write(b)
	w.Close()
	return out.Bytes()
}

func TestDecodeLegacyCsl1(t *testing.T) {
	src, _ := preset.Config("minimal")
	got, err := share.Decode("csl1:" + base64.RawURLEncoding.EncodeToString(deflated(src)))
	if err != nil || !bytes.Equal(got, src) {
		t.Fatal(err)
	}
}

func TestDecodeChecksum(t *testing.T) {
	src, _ := preset.Config("minimal")
	// A valid stream whose checksum belongs to other content.
	s := "csl2:" + base64.RawURLEncoding.EncodeToString(
		append([]byte{0, 0, 0, 0}, deflated(src)...),
	)
	if _, err := share.Decode(
		s,
	); err == nil ||
		!strings.Contains(err.Error(), "damaged or incomplete") {
		t.Fatal(err)
	}
	good := share.Encode(src)
	for _, bad := range []string{good[:len(good)/2], good[:len(good)-1], good[:20] + good[21:]} {
		if _, err := share.Decode(
			bad,
		); err == nil ||
			!strings.Contains(err.Error(), "damaged or incomplete") {
			t.Errorf("%d bytes: %v", len(bad), err)
		}
	}
	te := newEnv(t)
	if code := Main(
		[]string{"import", good[:len(good)-3]},
		te.Env,
	); code != 1 ||
		!strings.Contains(te.err.String(), "damaged or incomplete") {
		t.Fatal(code, te.err.String())
	}
}

func TestDecodeBombCsl2(t *testing.T) {
	big := make([]byte, 1<<20)
	if _, err := share.Decode(
		share.Encode(big),
	); err == nil ||
		!strings.Contains(err.Error(), "too large") {
		t.Fatal(err)
	}
}
