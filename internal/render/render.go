// Package render lays out styled spans on a line: it measures visible width,
// drops or truncates items that do not fit and writes ANSI/OSC 8 output.
package render

import (
	"bytes"
	"strings"
	"unicode"

	"github.com/mattn/go-runewidth"

	"github.com/Diaszano/csl/internal/theme"
)

// Span is a run of text with one style and an optional OSC 8 link.
type Span struct {
	Text  string
	Style theme.Style
	Link  string
}

// Item is one segment's output. Glue items attach to the previous item with no
// separator; Decor items are decoration only (a line with nothing else is dropped).
type Item struct {
	Spans    []Span
	Priority int
	Glue     bool
	Decor    bool
}

func (it Item) width() int {
	w := 0
	for _, s := range it.Spans {
		w += runewidth.StringWidth(s.Text)
	}
	return w
}

// Width is the visible width of the items joined by sep.
func Width(items []Item, sep string) int {
	sw := runewidth.StringWidth(sep)
	w := 0
	for i, it := range items {
		if i > 0 && !it.Glue {
			w += sw
		}
		w += it.width()
	}
	return w
}

// Fit drops the lowest-priority item (rightmost on ties) until the line fits width,
// then truncates the last remaining item with "…". Decor items go before the last
// content item, so a line is never left as decoration alone. width <= 0 means no limit.
func Fit(items []Item, sep string, width int) []Item {
	if width <= 0 {
		return items
	}
	out := append([]Item(nil), items...)
	for len(out) > 1 && Width(out, sep) > width {
		content := 0
		for _, it := range out {
			if !it.Decor {
				content++
			}
		}
		drop := -1
		for i, it := range out {
			if content <= 1 && !it.Decor {
				continue // keep the last content item; it gets truncated instead
			}
			if drop < 0 || it.Priority <= out[drop].Priority {
				drop = i
			}
		}
		if drop < 0 {
			break
		}
		out = append(out[:drop], out[drop+1:]...)
	}
	if len(out) == 1 && out[0].width() > width {
		out[0] = truncate(out[0], width)
	}
	return out
}

// truncate cuts the item to width cells, ending with "…". It cuts on grapheme
// cluster boundaries using the same measure as Width, so emoji and flags are never split.
func truncate(it Item, width int) Item {
	const tail = "…"
	budget := max(width-runewidth.StringWidth(tail), 0)
	var kept []Span
	used := 0
	for _, s := range it.Spans {
		w := runewidth.StringWidth(s.Text)
		if used+w <= budget {
			kept = append(kept, s)
			used += w
			continue
		}
		if cut := runewidth.Truncate(s.Text, budget-used, ""); cut != "" {
			s.Text = cut
			kept = append(kept, s)
		}
		break
	}
	if len(kept) == 0 {
		kept = []Span{{Style: it.Spans[0].Style}}
	}
	kept[len(kept)-1].Text += tail
	it.Spans = kept
	return it
}

func safeLink(l string) bool {
	return l != "" && !strings.ContainsFunc(l, unicode.IsControl)
}

// Write appends the items to b, joined by sep, with SGR styles for mode m.
func Write(b *bytes.Buffer, items []Item, sep string, m theme.Mode) {
	for i, it := range items {
		if i > 0 && !it.Glue {
			b.WriteString(sep)
		}
		for _, s := range it.Spans {
			if s.Text == "" {
				continue
			}
			link := safeLink(s.Link)
			if link {
				b.WriteString("\x1b]8;;" + s.Link + "\a")
			}
			if sgr := s.Style.SGR(m); sgr != "" {
				b.WriteString("\x1b[" + sgr + "m" + s.Text + "\x1b[0m")
			} else {
				b.WriteString(s.Text)
			}
			if link {
				b.WriteString("\x1b]8;;\a")
			}
		}
	}
}
