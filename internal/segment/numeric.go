package segment

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Diaszano/csl/internal/config"
)

// pctSegment registers a percentage meter (context, rate limits, spend limit).
// remainingPath, when set, is the field used for display = "remaining".
func pctSegment(
	name, pctPath, remainingPath, resetPath string,
	extra func(*Context, map[string]string),
) {
	Register(name, "{value}", func(c *Context, s *config.Segment) (Result, bool) {
		path := pctPath
		if s.Display == "remaining" && remainingPath != "" {
			if _, ok := c.In.Num(remainingPath); ok {
				path = remainingPath
			}
		}
		v, ok := c.Num(s, path)
		if !ok {
			return Result{}, false
		}
		if s.Display == "remaining" && path == pctPath {
			v = 100 - v
		}
		pct := strconv.Itoa(clampPct(v))
		bar := Bar(v, c.Bar)
		def := words(s.Label, bar)
		switch s.Display {
		case "pct", "remaining":
			def = words(s.Label, pct+"%")
		case "both":
			def = words(s.Label, bar, pct+"%")
		}
		vals := map[string]string{"value": def, "bar": bar, "pct": pct, "label": s.Label}
		if ra, ok := c.In.Num(resetPath); ok && resetPath != "" {
			vals["reset"] = HumanDuration((ra - float64(c.Now.Unix())) * 1000)
		}
		if extra != nil {
			extra(c, vals)
		}
		return Result{Vals: vals, Num: v, HasNum: true}, true
	})
}

// words joins the non-empty parts with single spaces (an empty label leaves no stray space).
func words(parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, " ")
}

func usd(v float64, decimals int) string { return fmt.Sprintf("$%.*f", decimals, v) }

func numSegment(name, format, path string, render func(float64) string) {
	Register(name, format, func(c *Context, s *config.Segment) (Result, bool) {
		v, ok := c.Num(s, path)
		if !ok {
			return Result{}, false
		}
		return Result{Vals: val(render(v)), Num: v, HasNum: true}, true
	})
}

func init() {
	pctSegment(
		"context",
		"context_window.used_percentage",
		"context_window.remaining_percentage",
		"",
		nil,
	)
	pctSegment(
		"rate_5h",
		"rate_limits.five_hour.used_percentage",
		"",
		"rate_limits.five_hour.resets_at",
		nil,
	)
	pctSegment(
		"rate_7d",
		"rate_limits.seven_day.used_percentage",
		"",
		"rate_limits.seven_day.resets_at",
		nil,
	)
	pctSegment(
		"spend_limit",
		"rate_limits.spend_limit.used_percentage",
		"",
		"rate_limits.spend_limit.resets_at",
		func(c *Context, vals map[string]string) {
			if u, ok := c.In.Num("rate_limits.spend_limit.used_usd"); ok {
				vals["used"] = usd(u, 2)
			}
			if l, ok := c.In.Num("rate_limits.spend_limit.limit_usd"); ok {
				vals["limit"] = usd(l, 2)
			}
			if p, ok := c.In.Str("rate_limits.spend_limit.period"); ok {
				vals["period"] = Sanitize(p)
			}
		},
	)

	Register("tokens", "{value}", func(c *Context, s *config.Segment) (Result, bool) {
		in, okI := c.Num(s, "context_window.total_input_tokens")
		out, okO := c.Num(s, "context_window.total_output_tokens")
		if !okI && !okO {
			return Result{}, false
		}
		size, _ := c.In.Num("context_window.context_window_size")
		return Result{Vals: map[string]string{
			"value": Compact(
				in + out,
			),
			"in":   Compact(in),
			"out":  Compact(out),
			"size": Compact(size),
		}, Num: in + out, HasNum: true}, true
	})

	Register("exceeds_200k", "{value}", func(c *Context, s *config.Segment) (Result, bool) {
		if on, _ := c.In.Bool("exceeds_200k_tokens"); !on {
			return Result{}, false
		}
		label := s.Text
		if label == "" {
			label = "⚠ 200k+"
		}
		return Result{Vals: val(label)}, true
	})

	Register("cost", "{value}", func(c *Context, s *config.Segment) (Result, bool) {
		v, ok := c.Num(s, "cost.total_cost_usd")
		if !ok {
			return Result{}, false
		}
		decimals := 2
		if s.Decimals != nil {
			decimals = max(*s.Decimals, 0)
		}
		return Result{Vals: val(usd(v, decimals)), Num: v, HasNum: true}, true
	})

	numSegment("duration", "{value}", "cost.total_duration_ms", HumanDuration)
	numSegment("api_duration", "{value}", "cost.total_api_duration_ms", HumanDuration)
	count := func(v float64) string { return strconv.Itoa(max(int(v), 0)) }
	numSegment("lines_added", "+{value}", "cost.total_lines_added", count)
	numSegment("lines_removed", "-{value}", "cost.total_lines_removed", count)

	Register("lines", "{value}", func(c *Context, s *config.Segment) (Result, bool) {
		a, okA := c.Num(s, "cost.total_lines_added")
		r, okR := c.Num(s, "cost.total_lines_removed")
		if !okA && !okR {
			return Result{}, false
		}
		added, removed := count(a), count(r)
		return Result{Vals: map[string]string{
			"value": "+" + added + " -" + removed, "added": added, "removed": removed,
		}}, true
	})
}
