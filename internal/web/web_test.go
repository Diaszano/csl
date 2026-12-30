package web

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Diaszano/csl/internal/config"
)

func TestEveryPresetRendersAndComesBackFromItsShareString(t *testing.T) {
	cat, err := NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for name, cfg := range cat.Presets {
		for _, sample := range cat.Samples {
			p, err := Render(cfg, sample, 120, time.Unix(1797000000, 0))
			if err != nil {
				t.Fatalf("%s/%s: %v", name, sample, err)
			}
			if p.ANSI == "" {
				t.Errorf("%s/%s: empty preview", name, sample)
			}
			back, err := Import(p.Share)
			if err != nil {
				t.Fatalf("%s: import: %v", name, err)
			}
			again, err := Render(back, sample, 120, time.Unix(1797000000, 0))
			if err != nil || again != p {
				t.Errorf("%s/%s: round trip changed the design: %v", name, sample, err)
			}
		}
	}
}

// The page holds the design as JSON between calls, so that trip must not change it.
func TestDesignSurvivesTheJSONOfThePage(t *testing.T) {
	cat, err := NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	withWhen, err := Import(`version = 1
[[line]]
segments = [{ type = "model", when = { field = "context_window.used_percentage", eq = 34 } }]`)
	if err != nil {
		t.Fatal(err)
	}
	cat.Presets["when"] = withWhen
	for name, cfg := range cat.Presets {
		b, err := json.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		var back config.Config
		if err := json.Unmarshal(b, &back); err != nil {
			t.Fatal(err)
		}
		want, err := Render(cfg, "full", 0, time.Unix(0, 0))
		if err != nil {
			t.Fatal(err)
		}
		got, err := Render(&back, "full", 0, time.Unix(0, 0))
		if err != nil || got.ANSI != want.ANSI {
			t.Errorf(
				"%s: preview changed after JSON: %q != %q (%v)",
				name,
				got.ANSI,
				want.ANSI,
				err,
			)
		}
	}
}

func TestSampleWithoutGitHidesTheBranch(t *testing.T) {
	cfg, err := Import("version = 1\n[[line]]\nsegments = [{ type = \"git\" }]\n")
	if err != nil {
		t.Fatal(err)
	}
	for sample, want := range map[string]bool{"full": true, "no-git": false} {
		p, err := Render(cfg, sample, 0, time.Unix(0, 0))
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(p.ANSI, "main"); got != want {
			t.Errorf("%s: branch shown = %v, want %v", sample, got, want)
		}
	}
}

func TestInvalidDesignsAreRefused(t *testing.T) {
	for _, in := range []string{"csl2:garbage", "version = 2", "nope ="} {
		if _, err := Import(in); err == nil {
			t.Errorf("Import(%q) accepted", in)
		}
	}
	cfg, _ := Import("version = 1")
	if _, err := Render(cfg, "unknown-sample", 0, time.Unix(0, 0)); err == nil {
		t.Error("unknown sample accepted")
	}
}
