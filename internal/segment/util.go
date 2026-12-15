package segment

import (
	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/render"
)

func buildText(_ *Context, s *config.Segment) (Result, bool) {
	return Result{Vals: map[string]string{"value": s.Text}, Decor: true}, true
}

func buildGroup(c *Context, s *config.Segment) (Result, bool) {
	punct := c.style(s.PunctStyle)
	var spans []render.Span
	shown := 0
	for i := range s.Children {
		it, ok := Render(c, &s.Children[i])
		if !ok {
			continue
		}
		if shown > 0 && s.Sep != "" {
			spans = append(spans, render.Span{Text: s.Sep, Style: punct})
		}
		spans = append(spans, it.Spans...)
		shown++
	}
	if shown == 0 {
		return Result{}, false
	}
	if s.Open != "" {
		spans = append([]render.Span{{Text: s.Open, Style: punct}}, spans...)
	}
	if s.Close != "" {
		spans = append(spans, render.Span{Text: s.Close, Style: punct})
	}
	return Result{Spans: spans}, true
}

func init() {
	Register("text", "{value}", buildText)
	Register("prefix", "{value}", buildText)
	Register("separator", "{value}", buildText)
	Register("group", "", buildGroup)
	// git is implemented in phase 2; until then it is always hidden so presets validate.
	Register("git", "", func(*Context, *config.Segment) (Result, bool) { return Result{}, false })
}
