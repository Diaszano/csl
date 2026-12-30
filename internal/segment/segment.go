// Package segment turns config segments plus the session input into render items.
package segment

import (
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/Diaszano/gocore/errorsx"

	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/gitinfo"
	"github.com/Diaszano/csl/internal/input"
	"github.com/Diaszano/csl/internal/render"
	"github.com/Diaszano/csl/internal/theme"
)

// Context is what a segment can read while rendering.
type Context struct {
	In    *input.Session
	Theme *theme.Theme
	Bar   config.Bar
	Now   time.Time
	Env   func(string) string
	Git   *gitinfo.Status // nil when no git segment is configured or the dir is not a repo
}

// Result is what a Builder returns. Vals feed the Format placeholders ("value" at least).
type Result struct {
	Vals   map[string]string
	Num    float64 // compared against Levels when HasNum
	HasNum bool
	Key    string        // looked up in ValueStyles (vim mode, PR state...)
	Link   string        // used when the segment's link option is "auto"
	Decor  bool          // decoration only: a line with nothing else is dropped
	Spans  []render.Span // when non-nil, replaces Format (group)
}

// Builder returns false to hide the segment.
type Builder func(c *Context, s *config.Segment) (Result, bool)

type entry struct {
	format string
	build  Builder
}

var registry = map[string]entry{}

// Register adds a segment type. Names are unique; defaultFormat is used when the config sets none.
func Register(name, defaultFormat string, b Builder) {
	if _, dup := registry[name]; dup {
		panic("segment: duplicate type " + name)
	}
	registry[name] = entry{defaultFormat, b}
}

// Types lists the registered segment types, sorted.
func Types() []string {
	out := make([]string, 0, len(registry))
	for k := range registry {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Sanitize replaces control characters (ESC, newlines...) so input data cannot inject terminal
// sequences, and drops format characters (bidi overrides, zero-width) so it cannot reorder the bar.
func Sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r),
			r == '\u2028',
			r == '\u2029': // line and paragraph separators too
			return ' '
		case r == '\u200D' || r >= 0xE0020 && r <= 0xE007F: // emoji: joiner and flag tag sequences
			return r
		case r == '\u200C': // zero width non-joiner: Persian and Indic text need it
			return r
		case unicode.Is(unicode.Cf, r):
			return -1
		}
		return r
	}, s)
}

// Str reads a string from the input, sanitized. A missing value is zero/present when s.ShowEmpty.
func (c *Context) Str(s *config.Segment, path string) (string, bool) {
	v, ok := c.In.Str(path)
	if !ok {
		return "", s.ShowEmpty
	}
	return Sanitize(v), true
}

// Num reads a number from the input. A missing value is 0/present when s.ShowEmpty.
func (c *Context) Num(s *config.Segment, path string) (float64, bool) {
	v, ok := c.In.Num(path)
	if !ok {
		return 0, s.ShowEmpty
	}
	return v, true
}

func (c *Context) style(s string) theme.Style {
	st, _ := theme.ParseStyle(
		s,
		c.Theme,
	) // Validate rejects bad styles up front; a bad one renders unstyled
	return st
}

func pickStyle(s *config.Segment, r Result) string {
	if st, ok := s.ValueStyles[r.Key]; ok && r.Key != "" {
		return st
	}
	if r.HasNum {
		best, found := s.Style, false
		var at float64
		for _, l := range s.Levels {
			if l.At <= r.Num && (!found || l.At >= at) {
				best, at, found = l.Style, l.At, true
			}
		}
		return best
	}
	return s.Style
}

func expand(format string, vals map[string]string) string {
	var b strings.Builder
	for {
		i := strings.IndexByte(format, '{')
		if i < 0 {
			break
		}
		j := strings.IndexByte(format[i:], '}')
		if j < 0 {
			break
		}
		b.WriteString(format[:i])
		b.WriteString(vals[format[i+1:i+j]])
		format = format[i+j+1:]
	}
	b.WriteString(format)
	return b.String()
}

// Render builds one segment. It returns false when the segment is hidden: unknown type,
// failed condition, no data or a panic inside the builder.
func Render(c *Context, s *config.Segment) (item render.Item, ok bool) {
	defer func() {
		if recover() != nil {
			item, ok = render.Item{}, false
		}
	}()
	e, known := registry[s.Type]
	if !known || (s.When != nil && !evalWhen(c, s.When)) {
		return render.Item{}, false
	}
	r, ok := e.build(c, s)
	if !ok {
		return render.Item{}, false
	}
	item = render.Item{Priority: s.Priority, Glue: s.Glue, Decor: r.Decor}
	if r.Spans != nil {
		item.Spans = r.Spans
		return item, true
	}
	format := s.Format
	if format == "" {
		format = e.format
	}
	txt := expand(format, r.Vals) // not trimmed: formats may pad on purpose (powerline blocks)
	if strings.TrimSpace(txt) == "" {
		return render.Item{}, false
	}
	if s.Icon != "" {
		txt = s.Icon + " " + txt
	}
	link := s.Link
	if link == "auto" || (link == "" && c.Env != nil && c.Env("FORCE_HYPERLINK") == "1") {
		link = r.Link
	}
	item.Spans = []render.Span{{Text: txt, Style: c.style(pickStyle(s, r)), Link: link}}
	return item, true
}

// Validate checks every segment type and style in the config.
func Validate(cfg *config.Config) error {
	for li, l := range cfg.Lines {
		for si := range l.Segments {
			if err := validateSegment(&l.Segments[si]); err != nil {
				return errorsx.Errorf("line %d segment %d: %w", li+1, si+1, err)
			}
		}
	}
	return nil
}

func validateSegment(s *config.Segment) error {
	if _, ok := registry[s.Type]; !ok {
		return errorsx.Errorf("unknown segment type %q", s.Type)
	}
	if err := validateOptions(s); err != nil {
		return err
	}
	styles := []string{s.Style, s.PunctStyle}
	for _, l := range s.Levels {
		styles = append(styles, l.Style)
	}
	for _, v := range s.ValueStyles {
		styles = append(styles, v)
	}
	for _, st := range styles {
		if err := theme.ValidStyle(st); err != nil {
			return err
		}
	}
	for i := range s.Children {
		if err := validateSegment(&s.Children[i]); err != nil {
			return err
		}
	}
	return nil
}
