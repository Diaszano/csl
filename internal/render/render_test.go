package render

import (
	"bytes"
	"testing"

	"github.com/Diaszano/csl/internal/theme"
)

func it(s string, p int) Item { return Item{Spans: []Span{{Text: s}}, Priority: p} }

func TestWidth(t *testing.T) {
	items := []Item{it("ab", 0), it("🙂", 0), {Spans: []Span{{Text: "c"}}, Glue: true}}
	if w := Width(items, " "); w != 6 {
		t.Fatal(w)
	}
}

func TestFitRemovesLowestPriorityRightmostFirst(t *testing.T) {
	got := Fit([]Item{it("aaaa", 1), it("bbbb", 0), it("cccc", 0)}, " ", 9)
	if Width(got, " ") != 9 || len(got) != 2 || got[1].Spans[0].Text != "bbbb" {
		t.Fatalf("%+v", got)
	}
}

func TestFitNoLimitKeepsEverything(t *testing.T) {
	in := []Item{it("aaaa", 0), it("bbbb", 0)}
	if got := Fit(in, " ", 0); len(got) != 2 {
		t.Fatalf("%+v", got)
	}
}

func TestFitTruncatesLast(t *testing.T) {
	got := Fit([]Item{it("日本語テキスト", 0)}, " ", 7)
	if txt := got[0].Spans[0].Text; txt != "日本語…" {
		t.Fatal(txt)
	}
}

func TestWriteSGRAndLink(t *testing.T) {
	var b bytes.Buffer
	bold := theme.Style{Bold: true}
	Write(
		&b,
		[]Item{{Spans: []Span{{Text: "x", Style: bold, Link: "https://e.x"}}}, it("y", 0)},
		" ",
		theme.ModeTrue,
	)
	want := "\x1b]8;;https://e.x\a\x1b[1mx\x1b[0m\x1b]8;;\a y"
	if b.String() != want {
		t.Fatalf("%q", b.String())
	}
}

func TestWriteNoColorDropsSGR(t *testing.T) {
	var b bytes.Buffer
	Write(
		&b,
		[]Item{{Spans: []Span{{Text: "x", Style: theme.Style{Bold: true}}}}},
		" ",
		theme.ModeNone,
	)
	if b.String() != "x" {
		t.Fatalf("%q", b.String())
	}
}

func TestWriteGlueHasNoSeparator(t *testing.T) {
	var b bytes.Buffer
	Write(
		&b,
		[]Item{it("a", 0), {Spans: []Span{{Text: "b"}}, Glue: true}, it("c", 0)},
		" ",
		theme.ModeNone,
	)
	if b.String() != "ab c" {
		t.Fatalf("%q", b.String())
	}
}

func TestWriteDropsLinkWithControlChars(t *testing.T) {
	var b bytes.Buffer
	Write(
		&b,
		[]Item{{Spans: []Span{{Text: "x", Link: "https://e.x\a\x1b[31m"}}}},
		" ",
		theme.ModeNone,
	)
	if b.String() != "x" {
		t.Fatalf("%q", b.String())
	}
}

func TestFitTruncatesGraphemes(t *testing.T) {
	flags := Fit([]Item{it("🇧🇷🇧🇷🇧🇷🇧🇷", 0)}, " ", 7)
	if got := flags[0].Spans[0].Text; got != "🇧🇷🇧🇷🇧🇷…" {
		t.Fatalf("flag cut inside a cluster: %q", got)
	}
	warn := Fit([]Item{it("⚠️⚠️⚠️⚠️⚠️", 0)}, " ", 6)
	if w := Width(warn, " "); w > 6 {
		t.Fatalf("overflow: width %d: %q", w, warn[0].Spans[0].Text)
	}
}

func TestFitDropsDecorBeforeLastContent(t *testing.T) {
	prefix := Item{Spans: []Span{{Text: "▸"}}, Decor: true}
	got := Fit([]Item{prefix, it("project-long", 0)}, " ", 5)
	if len(got) != 1 || got[0].Decor || got[0].Spans[0].Text != "proj…" {
		t.Fatalf("%+v", got)
	}
}

func TestFitKeepsDecorWhileContentRemains(t *testing.T) {
	prefix := Item{Spans: []Span{{Text: "▸"}}, Decor: true}
	got := Fit([]Item{prefix, it("aaaa", 0), it("bbbb", 0)}, " ", 7)
	if len(got) != 2 || !got[0].Decor || got[1].Spans[0].Text != "aaaa" {
		t.Fatalf("%+v", got)
	}
}
