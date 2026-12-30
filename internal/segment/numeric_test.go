package segment

import (
	"testing"

	"github.com/Diaszano/csl/internal/config"
)

func TestBar(t *testing.T) {
	b := config.Bar{Width: 10, Filled: "▰", Empty: "▱"}
	cases := map[float64]string{
		25: "▰▰▰▱▱▱▱▱▱▱", 0: "▱▱▱▱▱▱▱▱▱▱", 100: "▰▰▰▰▰▰▰▰▰▰",
		150: "▰▰▰▰▰▰▰▰▰▰", -5: "▱▱▱▱▱▱▱▱▱▱", 4.9: "▱▱▱▱▱▱▱▱▱▱",
	}
	for in, want := range cases {
		if g := Bar(in, b); g != want {
			t.Errorf("%v: %s", in, g)
		}
	}
}

func TestHumanDuration(t *testing.T) {
	cases := map[float64]string{
		42000:   "42s",
		185000:  "3m 5s",
		180000:  "3m",
		4800000: "1h 20m",
		3600000: "1h",
		0:       "0s",
		-5:      "0s",
	}
	for in, want := range cases {
		if g := HumanDuration(in); g != want {
			t.Errorf("%v: %s", in, g)
		}
	}
}

func TestCompact(t *testing.T) {
	cases := map[float64]string{
		999:     "999",
		1000:    "1k",
		12345:   "12.3k",
		1500000: "1.5M",
		999999:  "1M",
	}
	for in, want := range cases {
		if g := Compact(in); g != want {
			t.Errorf("%v: %s", in, g)
		}
	}
}

func TestNumericSegments(t *testing.T) {
	c := ctx(
		`{"context_window":{"used_percentage":25,"remaining_percentage":75,"total_input_tokens":12000,"total_output_tokens":345},
	"rate_limits":{"five_hour":{"used_percentage":10,"resets_at":7800},"spend_limit":{"used_percentage":50,"used_usd":5,"limit_usd":10,"period":"monthly"}},
	"cost":{"total_cost_usd":0.123456,"total_duration_ms":185000,"total_api_duration_ms":90000,"total_lines_added":42,"total_lines_removed":7},"exceeds_200k_tokens":true}`,
	)
	six := 6
	cases := []struct {
		seg  config.Segment
		want string
	}{
		{config.Segment{Type: "context", Label: "Context"}, "Context ▰▰▰▱▱▱▱▱▱▱"},
		{config.Segment{Type: "context", Display: "pct"}, "25%"},
		{config.Segment{Type: "context", Display: "both", Label: "C"}, "C ▰▰▰▱▱▱▱▱▱▱ 25%"},
		{config.Segment{Type: "context", Display: "remaining", Format: "{pct}%"}, "75%"},
		{config.Segment{Type: "rate_5h", Format: "{pct}% {reset}"}, "10% 2h 10m"},
		{
			config.Segment{Type: "spend_limit", Format: "{used}/{limit} {period}"},
			"$5.00/$10.00 monthly",
		},
		{config.Segment{Type: "tokens"}, "12.3k"},
		{
			config.Segment{Type: "cost", Decimals: &six, Format: "Cost ({value})"},
			"Cost ($0.123456)",
		},
		{config.Segment{Type: "cost"}, "$0.12"},
		{config.Segment{Type: "duration"}, "3m 5s"},
		{config.Segment{Type: "api_duration"}, "1m 30s"},
		{config.Segment{Type: "lines_added"}, "+42"},
		{config.Segment{Type: "lines_removed", Format: "Removed ({value})"}, "Removed (7)"},
		{config.Segment{Type: "lines"}, "+42 -7"},
		{config.Segment{Type: "exceeds_200k"}, "⚠ 200k+"},
	}
	for _, k := range cases {
		it, ok := Render(c, &k.seg)
		if !ok || text(it) != k.want {
			t.Errorf("%s: %q %v", k.seg.Type, text(it), ok)
		}
	}
	if _, ok := Render(c, &config.Segment{Type: "rate_7d"}); ok {
		t.Error("absent window must hide")
	}
}

func TestOutOfRangeAndWrongType(t *testing.T) {
	it, ok := Render(
		ctx(`{"context_window":{"used_percentage":150}}`),
		&config.Segment{Type: "context", Display: "pct"},
	)
	if !ok || text(it) != "100%" {
		t.Fatalf("clamp: %q", text(it))
	}
	if _, ok := Render(
		ctx(`{"context_window":{"used_percentage":"abc"}}`),
		&config.Segment{Type: "context"},
	); ok {
		t.Fatal("string percentage must hide")
	}
	it, ok = Render(ctx(`{}`), &config.Segment{Type: "context", Label: "Context", ShowEmpty: true})
	if !ok || text(it) != "Context ▱▱▱▱▱▱▱▱▱▱" {
		t.Fatalf("show_empty bar: %q", text(it))
	}
}
