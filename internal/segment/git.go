package segment

import (
	"strconv"

	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/render"
)

var defaultGitShow = []string{"dirty", "branch"}

// buildGit shows the parts listed in show, joined by spaces, between open and close.
// The dirty mark only appears when the status is known; counters only when above zero.
func buildGit(c *Context, s *config.Segment) (Result, bool) {
	g := c.Git
	if g == nil {
		return Result{}, false
	}
	show := s.Show
	if len(show) == 0 {
		show = defaultGitShow
	}
	base := c.style(s.Style)
	var parts []render.Span
	count := func(sym string, n int) {
		if n > 0 {
			parts = append(parts, render.Span{Text: sym + strconv.Itoa(n), Style: base})
		}
	}
	for _, p := range show {
		switch p {
		case "dirty":
			if !g.Known {
				continue
			}
			mark, key := "✓", "clean"
			if g.Dirty {
				mark, key = "✗", "dirty"
			}
			if g.Stale {
				if _, ok := s.ValueStyles["stale"]; ok {
					key = "stale"
				}
			}
			st, ok := s.ValueStyles[key]
			if !ok {
				st = s.Style
			}
			parts = append(parts, render.Span{Text: mark, Style: c.style(st)})
		case "branch":
			if b := Sanitize(g.Branch); b != "" {
				parts = append(parts, render.Span{Text: b, Style: base})
			}
		case "ahead":
			count("↑", g.Ahead)
		case "behind":
			count("↓", g.Behind)
		case "staged":
			count("+", g.Staged)
		case "modified":
			count("~", g.Modified)
		case "untracked":
			count("?", g.Untracked)
		case "stash":
			count("$", g.Stash)
		}
	}
	if len(parts) == 0 {
		return Result{}, false
	}
	punct := c.style(s.PunctStyle)
	var spans []render.Span
	if s.Open != "" {
		spans = append(spans, render.Span{Text: s.Open, Style: punct})
	}
	for i, p := range parts {
		if i > 0 {
			spans = append(spans, render.Span{Text: " "})
		}
		spans = append(spans, p)
	}
	if s.Close != "" {
		spans = append(spans, render.Span{Text: s.Close, Style: punct})
	}
	return Result{Spans: spans}, true
}
