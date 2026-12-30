package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDefaults(t *testing.T) {
	c, err := Parse([]byte("version = 1\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Theme != "catppuccin-mocha" || c.ColorMode != "auto" || c.TimeoutMS != 80 ||
		c.Separator != " " ||
		c.Bar.Width != 10 ||
		c.Bar.Filled != "▰" ||
		c.Bar.Empty != "▱" {
		t.Fatalf("%+v", c)
	}
}

func TestSegmentsAndWhen(t *testing.T) {
	c, err := Parse([]byte(`version = 1
[[line]]
segments = [ { type = "context", show_empty = true, when = { field = "context_window.used_percentage", gte = 50.0 }, levels = [ { at = 70.0, style = "yellow" } ] } ]`))
	if err != nil {
		t.Fatal(err)
	}
	s := c.Lines[0].Segments[0]
	if s.Type != "context" || !s.ShowEmpty || *s.When.Gte != 50 || s.Levels[0].Style != "yellow" {
		t.Fatalf("%+v", s)
	}
}

func TestGroupChildrenAndPunctStyle(t *testing.T) {
	c, err := Parse([]byte(`version = 1
[[line]]
segments = [ { type = "group", glue = true, punct_style = "muted", open = "(", children = [ { type = "effort" }, { type = "fast" } ] } ]`))
	if err != nil {
		t.Fatal(err)
	}
	g := c.Lines[0].Segments[0]
	if !g.Glue || g.PunctStyle != "muted" || g.Open != "(" || len(g.Children) != 2 ||
		g.Children[1].Type != "fast" {
		t.Fatalf("%+v", g)
	}
}

func TestRejects(t *testing.T) {
	for _, in := range []string{"version = 2", "", "version = 1\nbogus = 1", "not toml ["} {
		if _, err := Parse([]byte(in)); err == nil {
			t.Error("want error for", in)
		}
	}
}

func TestPath(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if p := Path(
		env(map[string]string{"CSL_CONFIG": "/x.toml", "HOME": "/h"}),
		"linux",
	); p != "/x.toml" {
		t.Fatal(p)
	}
	if p := Path(
		env(map[string]string{"XDG_CONFIG_HOME": "/xdg", "HOME": "/h"}),
		"linux",
	); p != filepath.Join(
		"/xdg",
		"csl",
		"config.toml",
	) {
		t.Fatal(p)
	}
	if p := Path(
		env(map[string]string{"HOME": "/h"}),
		"darwin",
	); p != filepath.Join(
		"/h",
		".config",
		"csl",
		"config.toml",
	) {
		t.Fatal(p)
	}
	if p := Path(
		env(map[string]string{"APPDATA": `C:\Users\u\AppData\Roaming`, "HOME": "/h"}),
		"windows",
	); p != filepath.Join(
		`C:\Users\u\AppData\Roaming`,
		"csl",
		"config.toml",
	) {
		t.Fatal(p)
	}
}

func TestEncodeRoundTripPresets(t *testing.T) {
	for _, p := range []string{"catppuccin-3l", "minimal", "compact", "powerline"} {
		b, err := os.ReadFile("../preset/presets/" + p + ".toml")
		if err != nil {
			t.Fatal(err)
		}
		a, err := Parse(b)
		if err != nil {
			t.Fatal(err)
		}
		out, err := Encode(a)
		if err != nil {
			t.Fatal(err)
		}
		c, err := Parse(out)
		if err != nil {
			t.Fatalf("%s: %v\n%s", p, err, out)
		}
		if !reflect.DeepEqual(a, c) {
			t.Fatalf("%s differs:\n%s", p, out)
		}
	}
}

func TestEncodeOmitsEmpty(t *testing.T) {
	c, _ := Parse([]byte("version = 1\n[[line]]\nsegments = [ { type = \"model\" } ]\n"))
	out, _ := Encode(c)
	if strings.Contains(string(out), `style = ""`) || strings.Contains(string(out), "show_empty") {
		t.Fatalf("%s", out)
	}
}

func TestEncodeKeepsWhenAndChildren(t *testing.T) {
	src := "version = 1\n[[line]]\nsegments = [ { type = \"group\", children = [ { type = \"cost\", when = { field = \"cost.total_cost_usd\", gte = 1.0 }, value_styles = { a = \"red\" } } ] } ]\n"
	a, _ := Parse([]byte(src))
	out, _ := Encode(a)
	c, err := Parse(out)
	if err != nil || !reflect.DeepEqual(a, c) {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestEncodeKeepsExplicitZeroPointers(t *testing.T) {
	src := "version = 1\n[[line]]\nsegments = [ { type = \"cost\", decimals = 0, when = { field = \"x\", gt = 0.0, lt = 0.0, gte = 0.0, lte = 0.0 } } ]\n"
	a, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	out, _ := Encode(a)
	c, err := Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	s := c.Lines[0].Segments[0]
	if s.Decimals == nil || s.When.Gt == nil || s.When.Lt == nil || s.When.Gte == nil ||
		s.When.Lte == nil {
		t.Fatalf("zero pointers dropped:\n%s", out)
	}
}

func TestEncodeKeepsInterval(t *testing.T) {
	src := "version = 1\n[[line]]\nsegments = [ { type = \"rotator\", interval = 7, children = [ { type = \"os\" } ] } ]\n"
	a, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	out, _ := Encode(a)
	c, err := Parse(out)
	if err != nil || !reflect.DeepEqual(a, c) {
		t.Fatalf("%v\n%s", err, out)
	}
	if iv := c.Lines[0].Segments[0].Interval; iv == nil || *iv != 7 {
		t.Fatalf("interval lost:\n%s", out)
	}
	if plain, _ := Parse(
		[]byte("version = 1\n[[line]]\nsegments = [ { type = \"os\" } ]\n"),
	); plain.Lines[0].Segments[0].Interval != nil {
		t.Fatal("unset interval must stay nil")
	}
}

func TestPathUsesUserProfileWithoutHome(t *testing.T) {
	env := map[string]string{"USERPROFILE": `C:\Users\ana`}
	got := Path(func(k string) string { return env[k] }, "linux")
	if got != filepath.Join(`C:\Users\ana`, ".config", "csl", "config.toml") {
		t.Fatal(got)
	}
}
