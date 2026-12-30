package segment

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/input"
	"github.com/Diaszano/csl/internal/render"
	"github.com/Diaszano/csl/internal/theme"
)

func ctx(js string) *Context {
	return &Context{
		In: input.Decode(strings.NewReader(js)),
		Theme: &theme.Theme{
			Colors: map[string]string{"red": "#ff0000", "yellow": "#ffff00", "green": "#00ff00"},
		},
		Bar: config.Bar{Width: 10, Filled: "▰", Empty: "▱"},
		Now: time.Unix(0, 0).UTC(),
		Env: func(string) string { return "" },
	}
}

func mustStyle(s string) theme.Style {
	st, err := theme.ParseStyle(s, ctx("{}").Theme)
	if err != nil {
		panic(err)
	}
	return st
}

func text(it render.Item) (s string) {
	for _, sp := range it.Spans {
		s += sp.Text
	}
	return
}

func init() {
	Register("t_num", "N {value}", func(c *Context, s *config.Segment) (Result, bool) {
		v, ok := c.Num(s, "n")
		return Result{Vals: map[string]string{"value": fmt.Sprint(v)}, Num: v, HasNum: true}, ok
	})
	Register("t_str", "{value}", func(c *Context, s *config.Segment) (Result, bool) {
		v, ok := c.Str(s, "s")
		return Result{Vals: map[string]string{"value": v}, Key: v}, ok
	})
	Register("t_panic", "", func(*Context, *config.Segment) (Result, bool) { panic("boom") })
}

func TestHiddenWhenMissing(t *testing.T) {
	if _, ok := Render(ctx(`{}`), &config.Segment{Type: "t_num"}); ok {
		t.Fatal("must hide")
	}
}

func TestShowEmpty(t *testing.T) {
	it, ok := Render(ctx(`{}`), &config.Segment{Type: "t_num", ShowEmpty: true})
	if !ok || text(it) != "N 0" {
		t.Fatal(text(it))
	}
}

func TestFormatIconLevels(t *testing.T) {
	s := &config.Segment{
		Type: "t_num", Format: "[{value}]{nope}", Icon: "●", Style: "green",
		Levels: []config.Level{{At: 90, Style: "red"}, {At: 70, Style: "yellow"}},
	}
	it, _ := Render(ctx(`{"n":75}`), s)
	if text(it) != "● [75]" || it.Spans[0].Style.FG != mustStyle("yellow").FG {
		t.Fatal(text(it))
	}
	it, _ = Render(ctx(`{"n":10}`), s)
	if it.Spans[0].Style.FG != mustStyle("green").FG {
		t.Fatal("below every level must use the base style")
	}
}

func TestValueStyles(t *testing.T) {
	it, _ := Render(
		ctx(`{"s":"INSERT"}`),
		&config.Segment{
			Type:        "t_str",
			Style:       "green",
			ValueStyles: map[string]string{"INSERT": "red"},
		},
	)
	if it.Spans[0].Style.FG != mustStyle("red").FG {
		t.Fatal("value style not applied")
	}
}

func TestWhen(t *testing.T) {
	gte := 50.0
	s := &config.Segment{Type: "t_num", When: &config.When{Field: "n", Gte: &gte}}
	if _, ok := Render(ctx(`{"n":40}`), s); ok {
		t.Fatal("40 < 50")
	}
	if _, ok := Render(ctx(`{"n":60}`), s); !ok {
		t.Fatal("60 >= 50")
	}
	if _, ok := Render(ctx(`{"n":"60"}`), s); ok {
		t.Fatal("string is not a number")
	}
	anyW := &config.Segment{
		Type: "t_num",
		When: &config.When{Any: []config.When{{Field: "x", Eq: true}, {Field: "n", Gte: &gte}}},
	}
	if _, ok := Render(ctx(`{"n":60}`), anyW); !ok {
		t.Fatal("any")
	}
	allW := &config.Segment{
		Type: "t_num",
		When: &config.When{All: []config.When{{Field: "x", Eq: true}, {Field: "n", Gte: &gte}}},
	}
	if _, ok := Render(ctx(`{"n":60}`), allW); ok {
		t.Fatal("all needs both")
	}
	eqW := &config.Segment{Type: "t_num", When: &config.When{Field: "fast", Eq: true}}
	if _, ok := Render(ctx(`{"n":1,"fast":true}`), eqW); !ok {
		t.Fatal("eq true")
	}
}

func TestPanicHides(t *testing.T) {
	if _, ok := Render(ctx(`{}`), &config.Segment{Type: "t_panic"}); ok {
		t.Fatal("panic must hide")
	}
}

func TestSanitize(t *testing.T) {
	it, _ := Render(ctx(`{"s":"a\nb\u001b[31mc"}`), &config.Segment{Type: "t_str"})
	if got := text(it); got != "a b [31mc" {
		t.Fatalf("%q", got)
	}
}

func TestSanitizeStripsFormatCharacters(t *testing.T) {
	// Bidi overrides/isolates and zero-width characters would reorder or hide parts of the bar.
	if got := Sanitize("ma\u202Ein\u202C\u2066x\u2069\u200B\u200E\uFEFFz"); got != "mainxz" {
		t.Fatalf("%q", got)
	}
	for _, keep := range []string{"👨\u200D👩\u200D👧", "❤\uFE0F", "🏳\uFE0F\u200D🌈", "🏴\U000E0067\U000E0062\U000E0065\U000E006E\U000E0067\U000E007F", "café ✓"} {
		if got := Sanitize(keep); got != keep {
			t.Errorf("%q became %q", keep, got)
		}
	}
}

func TestGroup(t *testing.T) {
	s := &config.Segment{
		Type:  "group",
		Open:  "(",
		Close: ")",
		Sep:   " | ",
		Children: []config.Segment{
			{Type: "t_str"}, {Type: "text", Text: "⚡fast"},
		},
	}
	it, ok := Render(ctx(`{"s":"high"}`), s)
	if !ok || text(it) != "(high | ⚡fast)" {
		t.Fatal(text(it))
	}
	empty := &config.Segment{
		Type:     "group",
		Open:     "(",
		Close:    ")",
		Children: []config.Segment{{Type: "t_str"}},
	}
	if _, ok := Render(ctx(`{}`), empty); ok {
		t.Fatal("empty group must hide")
	}
}

func TestTextIsDecor(t *testing.T) {
	it, ok := Render(ctx(`{}`), &config.Segment{Type: "prefix", Text: "▸"})
	if !ok || !it.Decor || text(it) != "▸" {
		t.Fatalf("%+v", it)
	}
}

func TestValidate(t *testing.T) {
	bad := &config.Config{Lines: []config.Line{{Segments: []config.Segment{{Type: "nope"}}}}}
	if Validate(bad) == nil {
		t.Fatal("unknown type")
	}
	badStyle := &config.Config{
		Lines: []config.Line{
			{Segments: []config.Segment{{Type: "t_str", Style: "bold nosuchcolor"}}},
		},
	}
	if Validate(badStyle) == nil {
		t.Fatal("bad style")
	}
	ok := &config.Config{
		Lines: []config.Line{
			{
				Segments: []config.Segment{
					{
						Type:   "t_str",
						Style:  "bold purple",
						Levels: []config.Level{{At: 1, Style: "red"}},
					},
				},
			},
		},
	}
	if err := Validate(ok); err != nil {
		t.Fatal(err)
	}
}

func TestSanitizeLineSeparatorsAndZWNJ(t *testing.T) {
	if got := Sanitize("a\u2028b\u2029c"); got != "a b c" {
		t.Fatalf("%q", got)
	}
	if got := Sanitize("می\u200cخواهم"); got != "می\u200cخواهم" {
		t.Fatalf("ZWNJ lost: %q", got)
	}
}
