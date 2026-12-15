package config

import (
	"path/filepath"
	"testing"
)

func TestDefaults(t *testing.T) {
	c, err := Parse([]byte("version = 1\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Theme != "catppuccin-mocha" || c.ColorMode != "auto" || c.TimeoutMS != 80 || c.Separator != " " ||
		c.Bar.Width != 10 || c.Bar.Filled != "▰" || c.Bar.Empty != "▱" {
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
	if !g.Glue || g.PunctStyle != "muted" || g.Open != "(" || len(g.Children) != 2 || g.Children[1].Type != "fast" {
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
	if p := Path(env(map[string]string{"CSL_CONFIG": "/x.toml", "HOME": "/h"}), "linux"); p != "/x.toml" {
		t.Fatal(p)
	}
	if p := Path(env(map[string]string{"XDG_CONFIG_HOME": "/xdg", "HOME": "/h"}), "linux"); p != filepath.Join("/xdg", "csl", "config.toml") {
		t.Fatal(p)
	}
	if p := Path(env(map[string]string{"HOME": "/h"}), "darwin"); p != filepath.Join("/h", ".config", "csl", "config.toml") {
		t.Fatal(p)
	}
	if p := Path(env(map[string]string{"APPDATA": `C:\Users\u\AppData\Roaming`, "HOME": "/h"}), "windows"); p != filepath.Join(`C:\Users\u\AppData\Roaming`, "csl", "config.toml") {
		t.Fatal(p)
	}
}
