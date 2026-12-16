package cli

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"os"
	"strings"
	"testing"

	"github.com/Diaszano/csl/internal/preset"
)

func TestEncodeDecodeRoundTrip(t *testing.T) {
	src, _ := preset.Config("powerline")
	s := Encode(src)
	if !strings.HasPrefix(s, "csl1:") || strings.ContainsAny(s, "+/= \n") {
		t.Fatal(s)
	}
	got, err := Decode("  " + s[:10] + "\n" + s[10:] + " ")
	if err != nil || !bytes.Equal(got, src) {
		t.Fatal(err, string(got))
	}
}

func TestDecodeRejects(t *testing.T) {
	good := Encode([]byte("version = 1\n"))
	for _, bad := range []string{"", "abc", "csl1:!!!", "csl2:" + good[5:], good[:len(good)-4]} {
		if _, err := Decode(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestDecodeBomb(t *testing.T) {
	var b bytes.Buffer
	w, _ := flate.NewWriter(&b, flate.BestCompression)
	w.Write(make([]byte, 1<<20))
	w.Close()
	if _, err := Decode("csl1:" + base64.RawURLEncoding.EncodeToString(b.Bytes())); err == nil {
		t.Fatal("1 MiB design accepted")
	}
}

func TestImportValidates(t *testing.T) {
	te := newEnv(t)
	s := Encode([]byte("version = 1\n[[line]]\nsegments = [ { type = \"nope\" } ]\n"))
	if code := Main([]string{"import", s}, te.Env); code != 1 || !strings.Contains(te.err.String(), "nope") {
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
	s := Encode(min)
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
	got, err := Decode(te.out.String())
	want, _ := preset.Config(preset.Default)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatal(err)
	}
}

func TestImportFlagAfterString(t *testing.T) {
	te := newEnv(t)
	Main([]string{"init"}, te.Env)
	min, _ := preset.Config("minimal")
	if code := Main([]string{"import", Encode(min), "--force"}, te.Env); code != 0 {
		t.Fatal(code, te.err.String())
	}
	if got, _ := os.ReadFile(te.configPath()); !bytes.Equal(got, min) {
		t.Fatal("not imported")
	}
}
