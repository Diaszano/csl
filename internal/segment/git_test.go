package segment

import (
	"strings"
	"testing"

	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/gitinfo"
	"github.com/Diaszano/csl/internal/render"
)

func gitSeg() *config.Segment {
	return &config.Segment{
		Type: "git", Style: "green", Show: []string{"dirty", "branch"},
		Open: "(", Close: ")", PunctStyle: "red",
		ValueStyles: map[string]string{"dirty": "yellow", "clean": "yellow"},
	}
}

func TestGitSegmentScriptLook(t *testing.T) {
	c := ctx("{}")
	c.Git = &gitinfo.Status{Branch: "main", Known: true}
	it, ok := Render(c, gitSeg())
	want := []render.Span{
		{Text: "(", Style: mustStyle("red")},
		{Text: "✓", Style: mustStyle("yellow")},
		{Text: " "},
		{Text: "main", Style: mustStyle("green")},
		{Text: ")", Style: mustStyle("red")},
	}
	if !ok || len(it.Spans) != len(want) {
		t.Fatalf("%v %+v", ok, it.Spans)
	}
	for i := range want {
		if it.Spans[i] != want[i] {
			t.Fatalf("span %d: %+v want %+v", i, it.Spans[i], want[i])
		}
	}
	c.Git.Dirty = true
	it, _ = Render(c, gitSeg())
	if text(it) != "(✗ main)" {
		t.Fatalf("%q", text(it))
	}
}

func TestGitSegmentUnknownDirtyShowsBranchOnly(t *testing.T) {
	c := ctx("{}")
	c.Git = &gitinfo.Status{Branch: "main"}
	it, ok := Render(c, gitSeg())
	if !ok || text(it) != "(main)" {
		t.Fatalf("%v %q", ok, text(it))
	}
}

func TestGitSegmentStaleStyle(t *testing.T) {
	c := ctx("{}")
	c.Git = &gitinfo.Status{Branch: "main", Known: true, Stale: true}
	s := gitSeg()
	s.ValueStyles["stale"] = "red"
	it, _ := Render(c, s)
	if it.Spans[1].Style != mustStyle("red") {
		t.Fatalf("stale mark style %+v", it.Spans[1])
	}
}

func TestGitSegmentCountersAndHidden(t *testing.T) {
	c := ctx("{}")
	c.Git = &gitinfo.Status{
		Branch:    "main",
		Known:     true,
		Ahead:     2,
		Behind:    0,
		Untracked: 0,
		Staged:    3,
	}
	s := &config.Segment{
		Type: "git",
		Show: []string{"branch", "ahead", "behind", "untracked", "staged"},
	}
	it, ok := Render(c, s)
	if !ok || text(it) != "main ↑2 +3" {
		t.Fatalf("%v %q", ok, text(it))
	}
	c.Git = nil
	if _, ok := Render(c, s); ok {
		t.Fatal("shown without git data")
	}
	c.Git = &gitinfo.Status{}
	if _, ok := Render(c, &config.Segment{Type: "git", Show: []string{"branch"}}); ok {
		t.Fatal("shown with nothing to show")
	}
}

func TestGitSegmentStash(t *testing.T) {
	c := ctx("{}")
	c.Git = &gitinfo.Status{Branch: "main", Known: true, Stash: 2}
	s := &config.Segment{Type: "git", Show: []string{"branch", "stash"}}
	if it, ok := Render(c, s); !ok || text(it) != "main $2" {
		t.Fatalf("%v %q", ok, text(it))
	}
	c.Git.Stash = 0
	if it, _ := Render(c, s); text(it) != "main" {
		t.Fatalf("zero stash must hide: %q", text(it))
	}
}

func TestGitSegmentDefaultShow(t *testing.T) {
	c := ctx("{}")
	c.Git = &gitinfo.Status{Branch: "dev", Known: true, Dirty: true}
	it, _ := Render(c, &config.Segment{Type: "git"})
	if text(it) != "✗ dev" {
		t.Fatalf("%q", text(it))
	}
}

func TestGitSegmentSanitizesBranch(t *testing.T) {
	c := ctx("{}")
	c.Git = &gitinfo.Status{Branch: "a\x1b[31mb"}
	it, _ := Render(c, &config.Segment{Type: "git", Show: []string{"branch"}})
	if strings.ContainsRune(text(it), 0x1b) {
		t.Fatalf("%q", text(it))
	}
}

func TestForceHyperlinkUsesNaturalLink(t *testing.T) {
	c := ctx(`{"pr":{"number":12,"url":"https://example.com/pr/12"}}`)
	c.Env = func(k string) string {
		if k == "FORCE_HYPERLINK" {
			return "1"
		}
		return ""
	}
	it, ok := Render(c, &config.Segment{Type: "pr"})
	if !ok || it.Spans[0].Link != "https://example.com/pr/12" {
		t.Fatalf("%v %+v", ok, it.Spans)
	}
}
