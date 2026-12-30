package theme

import (
	"strings"

	"github.com/Diaszano/gocore/errorsx"
)

// Style is a set of attributes plus foreground and background colors.
type Style struct {
	Bold, Dim, Italic, Underline bool
	FG, BG                       Color
}

func resolveColor(word string, th *Theme) (Color, bool) {
	if th != nil {
		if v, ok := th.Colors[word]; ok {
			return parseLiteral(v)
		}
	}
	if c, ok := parseLiteral(word); ok {
		return c, true
	}
	return parseANSI(word)
}

func applyAttr(st *Style, w string) bool {
	switch w {
	case "bold":
		st.Bold = true
	case "dim":
		st.Dim = true
	case "italic":
		st.Italic = true
	case "underline":
		st.Underline = true
	default:
		return false
	}
	return true
}

// IsAttr reports whether w is a style attribute (bold, dim, ...) rather than a color.
func IsAttr(w string) bool {
	var scratch Style
	return applyAttr(&scratch, w)
}

// ParseStyle parses words such as "bold italic blue bg:#112233". Colors are theme names,
// "#rrggbb", an index 0-255 or an ANSI name (black..white, bright-*).
func ParseStyle(s string, th *Theme) (Style, error) {
	var st Style
	for _, w := range strings.Fields(s) {
		if applyAttr(&st, w) {
			continue
		}
		if bgWord, isBG := strings.CutPrefix(w, "bg:"); isBG {
			c, ok := resolveColor(bgWord, th)
			if !ok {
				return Style{}, errorsx.Errorf("unknown color %q in style %q", bgWord, s)
			}
			st.BG = c
			continue
		}
		c, ok := resolveColor(w, th)
		if !ok {
			return Style{}, errorsx.Errorf("unknown color %q in style %q", w, s)
		}
		st.FG = c
	}
	return st, nil
}

// ValidStyle checks a style string without a theme: theme color names are accepted
// when they are one of RequiredKeys (every theme defines them).
func ValidStyle(s string) error {
	for _, w := range strings.Fields(s) {
		var scratch Style
		if applyAttr(&scratch, w) {
			continue
		}
		w = strings.TrimPrefix(w, "bg:")
		if isRequiredKey(w) {
			continue
		}
		if _, ok := resolveColor(w, nil); !ok {
			return errorsx.Errorf("unknown color %q in style %q", w, s)
		}
	}
	return nil
}

// SGR returns the semicolon-joined SGR parameters ("" when there is nothing to emit).
func (st Style) SGR(m Mode) string {
	if m == ModeNone {
		return ""
	}
	var parts []string
	for _, a := range []struct {
		on   bool
		code string
	}{{st.Bold, "1"}, {st.Dim, "2"}, {st.Italic, "3"}, {st.Underline, "4"}} {
		if a.on {
			parts = append(parts, a.code)
		}
	}
	if fg := st.FG.sgr(m, false); fg != "" {
		parts = append(parts, fg)
	}
	if bg := st.BG.sgr(m, true); bg != "" {
		parts = append(parts, bg)
	}
	return strings.Join(parts, ";")
}
