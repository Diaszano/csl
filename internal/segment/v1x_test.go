package segment

import (
	"errors"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Diaszano/csl/internal/config"
)

func render1(t *testing.T, c *Context, s *config.Segment) string {
	t.Helper()
	it, ok := Render(c, s)
	if !ok {
		return "<hidden>"
	}
	return text(it)
}

func TestV1xTypesRegistered(t *testing.T) {
	for _, n := range []string{"added_dirs", "prompt_cache", "host", "user", "os", "rotator"} {
		if !slices.Contains(Types(), n) {
			t.Errorf("type %s not registered", n)
		}
	}
}

func TestAddedDirs(t *testing.T) {
	s := &config.Segment{Type: "added_dirs"}
	for js, want := range map[string]string{
		`{"workspace":{"added_dirs":["/a","/b"]}}`: "+2 dirs",
		`{"workspace":{"added_dirs":[]}}`:          "<hidden>",
		`{"workspace":{"added_dirs":"oops"}}`:      "<hidden>",
		`{}`:                                       "<hidden>",
	} {
		if got := render1(t, ctx(js), s); got != want {
			t.Errorf("%s: %q want %q", js, got, want)
		}
	}
	if got := render1(
		t,
		ctx(`{}`),
		&config.Segment{Type: "added_dirs", ShowEmpty: true, Format: "{value}"},
	); got != "0" {
		t.Errorf("show_empty: %q", got)
	}
	lv := &config.Segment{
		Type:   "added_dirs",
		Style:  "green",
		Levels: []config.Level{{At: 2, Style: "red"}},
	}
	it, _ := Render(ctx(`{"workspace":{"added_dirs":["/a","/b"]}}`), lv)
	if it.Spans[0].Style.FG != mustStyle("red").FG {
		t.Error("levels must apply to the count")
	}
}

func TestPromptCache(t *testing.T) {
	s := &config.Segment{Type: "prompt_cache"}
	for js, want := range map[string]string{
		`{"prompt_cache":{"state":"warm","hit_ratio":0.873,"expires_in_seconds":250}}`: "warm 87% 4m 10s",
		`{"prompt_cache":{"status":"COLD"}}`:                                           "cold",
		`{"prompt_cache":{"warm":true}}`:                                               "warm",
		`{"prompt_cache":{"warm":false,"hit_rate":0}}`:                                 "cold 0%",
		`{"prompt_cache":{"hit_percentage":42.9}}`:                                     "43%",
		`{"prompt_cache":{"hit_ratio":1}}`:                                             "100%",
		`{"prompt_cache":{"expires_at":250}}`:                                          "warm 4m 10s", // unix seconds, now = 0
		`{"prompt_cache":{"expires_at":"1970-01-01T00:04:10Z"}}`:                       "warm 4m 10s", // RFC 3339
		`{"prompt_cache":{"expires_in":0}}`:                                            "cold",        // expired
		`{"prompt_cache":{"state":"warm","ttl_seconds":3600}}`:                         "warm 1h",
		`{"prompt_cache":{"state":"a\u001bb"}}`:                                        "a b",
		`{"prompt_cache":{}}`:                                                          "<hidden>",
		`{"prompt_cache":"x"}`:                                                         "<hidden>",
		`{}`:                                                                           "<hidden>",
	} {
		if got := render1(t, ctx(js), s); got != want {
			t.Errorf("%s: %q want %q", js, got, want)
		}
	}
	c := ctx(`{"prompt_cache":{"expires_at":1700000250000}}`) // unix milliseconds
	c.Now = time.Unix(1700000000, 0)
	if got := render1(t, c, s); got != "warm 4m 10s" {
		t.Errorf("ms timestamp: %q", got)
	}
	f := &config.Segment{Type: "prompt_cache", Format: "[{state}|{hit}|{expires}]"}
	if got := render1(
		t,
		ctx(`{"prompt_cache":{"state":"warm","hit_ratio":0.5}}`),
		f,
	); got != "[warm|50%|]" {
		t.Errorf("format keys: %q", got)
	}
	if got := render1(
		t,
		ctx(`{}`),
		&config.Segment{Type: "prompt_cache", ShowEmpty: true},
	); got != "cold" {
		t.Errorf("show_empty: %q", got)
	}
	vs := &config.Segment{
		Type:        "prompt_cache",
		Style:       "green",
		ValueStyles: map[string]string{"cold": "red"},
	}
	it, _ := Render(ctx(`{"prompt_cache":{"state":"cold"}}`), vs)
	if it.Spans[0].Style.FG != mustStyle("red").FG {
		t.Error("value_styles must apply to the state")
	}
}

func TestHostUserOS(t *testing.T) {
	old := hostname
	defer func() { hostname = old }()
	hostname = func() (string, error) { return "mac.local.lan", nil }
	if got := render1(t, ctx(`{}`), &config.Segment{Type: "host"}); got != "mac" {
		t.Errorf("host: %q", got)
	}
	if got := render1(
		t,
		ctx(`{}`),
		&config.Segment{Type: "host", Mode: "full"},
	); got != "mac.local.lan" {
		t.Errorf("host full: %q", got)
	}
	hostname = func() (string, error) { return "", errors.New("no hostname") }
	if got := render1(t, ctx(`{}`), &config.Segment{Type: "host"}); got != "<hidden>" {
		t.Errorf("host error: %q", got)
	}

	c := ctx(`{}`)
	env := map[string]string{}
	c.Env = func(k string) string { return env[k] }
	if got := render1(t, c, &config.Segment{Type: "user"}); got != "<hidden>" {
		t.Errorf("user without env: %q", got)
	}
	env["USERNAME"] = "ana"
	if got := render1(t, c, &config.Segment{Type: "user"}); got != "ana" {
		t.Errorf("USERNAME: %q", got)
	}
	env["USER"] = "bia\x1b"
	if got := render1(t, c, &config.Segment{Type: "user"}); got != "bia " {
		t.Errorf("USER wins and is sanitized: %q", got)
	}
	c.Env = nil
	if got := render1(t, c, &config.Segment{Type: "user"}); got != "<hidden>" {
		t.Errorf("nil env: %q", got)
	}

	if got := render1(t, ctx(`{}`), &config.Segment{Type: "os"}); got != runtime.GOOS {
		t.Errorf("os: %q", got)
	}
	vs := &config.Segment{Type: "os", ValueStyles: map[string]string{runtime.GOOS: "red"}}
	it, _ := Render(ctx(`{}`), vs)
	if it.Spans[0].Style.FG != mustStyle("red").FG {
		t.Error("os value_styles")
	}
}

func TestRotator(t *testing.T) {
	five := 5
	s := &config.Segment{Type: "rotator", Interval: &five, Children: []config.Segment{
		{Type: "text", Text: "a"}, {Type: "t_str"}, {Type: "text", Text: "c", Style: "red"},
	}}
	at := func(js string, sec int64) string {
		c := ctx(js)
		c.Now = time.Unix(sec, 0)
		return render1(t, c, s)
	}
	// every child visible: a, s, c in 5 second slots
	for sec, want := range map[int64]string{0: "a", 4: "a", 5: "S", 10: "c", 15: "a"} {
		if got := at(`{"s":"S"}`, sec); got != want {
			t.Errorf("t=%d: %q want %q", sec, got, want)
		}
	}
	// the hidden child leaves no blank slot: the cycle is a, c
	for sec, want := range map[int64]string{0: "a", 5: "c", 10: "a"} {
		if got := at(`{}`, sec); got != want {
			t.Errorf("hidden child t=%d: %q want %q", sec, got, want)
		}
	}
	c := ctx(`{}`)
	c.Now = time.Unix(5, 0)
	it, _ := Render(c, s)
	if it.Spans[0].Style.FG != mustStyle("red").FG {
		t.Error("the child keeps its own style")
	}
	def := &config.Segment{
		Type:     "rotator",
		Children: []config.Segment{{Type: "text", Text: "a"}, {Type: "text", Text: "b"}},
	}
	c.Now = time.Unix(4, 0)
	if got := render1(t, c, def); got != "a" {
		t.Errorf("default interval is 5s: %q", got)
	}
	c.Now = time.Unix(5, 0)
	if got := render1(t, c, def); got != "b" {
		t.Errorf("default interval is 5s: %q", got)
	}
	none := &config.Segment{Type: "rotator", Children: []config.Segment{{Type: "t_str"}}}
	if got := render1(t, ctx(`{}`), none); got != "<hidden>" {
		t.Errorf("no visible child: %q", got)
	}
}

func TestValidateV1x(t *testing.T) {
	zero, neg, ok := 0, -3, 10
	one := func(s config.Segment) error {
		return Validate(&config.Config{Lines: []config.Line{{Segments: []config.Segment{s}}}})
	}
	kids := []config.Segment{{Type: "os"}}
	for name, tc := range map[string]struct {
		seg  config.Segment
		want string // "" = valid
	}{
		"interval 0":        {config.Segment{Type: "rotator", Interval: &zero, Children: kids}, "interval"},
		"interval negative": {config.Segment{Type: "rotator", Interval: &neg, Children: kids}, "interval"},
		"no children":       {config.Segment{Type: "rotator"}, "children"},
		"nested bad":        {config.Segment{Type: "group", Children: []config.Segment{{Type: "rotator"}}}, "children"},
		"host mode":         {config.Segment{Type: "host", Mode: "fqdn"}, "mode"},
		"rotator ok":        {config.Segment{Type: "rotator", Interval: &ok, Children: kids}, ""},
		"rotator default":   {config.Segment{Type: "rotator", Children: kids}, ""},
		"host full":         {config.Segment{Type: "host", Mode: "full"}, ""},
	} {
		err := one(tc.seg)
		if tc.want == "" && err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s: error %v must mention %q", name, err, tc.want)
		}
	}
}

func TestPromptCacheAbsurdExpiry(t *testing.T) {
	out := render1(
		t,
		ctx(`{"prompt_cache":{"state":"warm","expires_in_seconds":1e308}}`),
		&config.Segment{Type: "prompt_cache"},
	)
	if out != "warm" {
		t.Fatalf("%q", out)
	}
}
