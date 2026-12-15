package theme

import "testing"

func TestSGRTruecolor(t *testing.T) {
	th := &Theme{Colors: map[string]string{"blue": "#89b4fa"}}
	st, err := ParseStyle("bold italic blue bg:#112233", th)
	if err != nil {
		t.Fatal(err)
	}
	if got := st.SGR(ModeTrue); got != "1;3;38;2;137;180;250;48;2;17;34;51" {
		t.Fatal(got)
	}
}

func TestDowngrade(t *testing.T) {
	st, _ := ParseStyle("#ff0000", &Theme{})
	if g := st.SGR(Mode256); g != "38;5;196" {
		t.Fatal(g)
	}
	if g := st.SGR(Mode16); g != "91" {
		t.Fatal(g)
	}
	st, _ = ParseStyle("#cba6f7", &Theme{})
	if g := st.SGR(Mode256); g != "38;5;183" {
		t.Fatal(g)
	}
	if g := st.SGR(ModeNone); g != "" {
		t.Fatal(g)
	}
}

func TestIndexedAndANSIColors(t *testing.T) {
	st, _ := ParseStyle("bright-red bg:blue", &Theme{})
	if g := st.SGR(Mode16); g != "91;44" {
		t.Fatal(g)
	}
	st, _ = ParseStyle("200", &Theme{})
	if g := st.SGR(Mode256); g != "38;5;200" {
		t.Fatal(g)
	}
	if g := st.SGR(ModeTrue); g != "38;5;200" {
		t.Fatal(g)
	}
}

func TestDetectMode(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	cases := []struct {
		set  string
		env  map[string]string
		want Mode
	}{
		{"auto", map[string]string{"COLORTERM": "truecolor"}, ModeTrue},
		{"auto", map[string]string{"COLORTERM": "24bit"}, ModeTrue},
		{"auto", map[string]string{"TERM": "xterm-256color"}, Mode256},
		{"auto", map[string]string{"TERM": "xterm"}, Mode16},
		{"auto", map[string]string{"NO_COLOR": "1", "COLORTERM": "truecolor"}, ModeNone},
		{"truecolor", map[string]string{"NO_COLOR": "1"}, ModeNone},
		{"256", nil, Mode256},
	}
	for _, c := range cases {
		if g := DetectMode(c.set, env(c.env)); g != c.want {
			t.Errorf("%+v: %v", c, g)
		}
	}
}

func TestParseStyleErrors(t *testing.T) {
	if _, err := ParseStyle("nosuchcolor", &Theme{}); err == nil {
		t.Fatal("want error")
	}
}

func TestValidStyle(t *testing.T) {
	for _, ok := range []string{"bold purple", "italic text", "bg:muted #fff000", "bright-red", "bold 42", ""} {
		if err := ValidStyle(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	if err := ValidStyle("bold nosuchcolor"); err == nil {
		t.Fatal("want error")
	}
}

func TestParseThemeMissingKey(t *testing.T) {
	if _, err := ParseTheme("x", []byte(`text = "#ffffff"`)); err == nil {
		t.Fatal("want error")
	}
}

func TestParseThemeOK(t *testing.T) {
	data := []byte(`text="#cdd6f4"
muted="#585b70"
subtle="#7f849c"
red="#f38ba8"
green="#a6e3a1"
yellow="#f9e2af"
blue="#89b4fa"
purple="#cba6f7"
pink="#f5c2e7"
orange="#fab387"
cyan="#74c7ec"`)
	th, err := ParseTheme("mocha", data)
	if err != nil || th.Name != "mocha" || th.Colors["purple"] != "#cba6f7" {
		t.Fatal(th, err)
	}
}
