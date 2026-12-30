package theme

import (
	"strconv"
	"strings"
)

type colorKind uint8

const (
	kindNone colorKind = iota
	kindRGB
	kindIndex
)

// Color is empty, an RGB triple or an indexed (0-255) color. It is comparable.
type Color struct {
	kind    colorKind
	r, g, b uint8
	idx     uint8
}

var ansiNames = map[string]uint8{
	"black": 0, "red": 1, "green": 2, "yellow": 3, "blue": 4, "magenta": 5, "cyan": 6, "white": 7,
}

// xterm16 is the standard xterm palette, used to approximate RGB in 16-color mode.
var xterm16 = [16][3]uint8{
	{0, 0, 0},
	{205, 0, 0},
	{0, 205, 0},
	{205, 205, 0},
	{0, 0, 238},
	{205, 0, 205},
	{0, 205, 205},
	{229, 229, 229},
	{127, 127, 127},
	{255, 0, 0},
	{0, 255, 0},
	{255, 255, 0},
	{92, 92, 255},
	{255, 0, 255},
	{0, 255, 255},
	{255, 255, 255},
}

var cubeLevels = [6]uint8{0, 95, 135, 175, 215, 255}

// parseLiteral accepts "#rrggbb" or an index 0-255.
func parseLiteral(s string) (Color, bool) {
	if len(s) == 7 && s[0] == '#' {
		// 6 hex digits fit in 24 bits, so the uint8 casts below cannot overflow.
		v, err := strconv.ParseUint(s[1:], 16, 24)
		if err != nil {
			return Color{}, false
		}
		return Color{kind: kindRGB, r: uint8(v >> 16), g: uint8(v >> 8), b: uint8(v)}, true
	}
	if n, err := strconv.Atoi(s); err == nil && n >= 0 && n <= 255 {
		return Color{kind: kindIndex, idx: uint8(n)}, true
	}
	return Color{}, false
}

func parseANSI(s string) (Color, bool) {
	bright := strings.HasPrefix(s, "bright-")
	n, ok := ansiNames[strings.TrimPrefix(s, "bright-")]
	if !ok {
		return Color{}, false
	}
	if bright {
		n += 8
	}
	return Color{kind: kindIndex, idx: n}, true
}

func (c Color) rgb() (r, g, b uint8) {
	if c.kind == kindRGB {
		return c.r, c.g, c.b
	}
	n := c.idx
	switch {
	case n < 16:
		p := xterm16[n]
		return p[0], p[1], p[2]
	case n < 232:
		n -= 16
		return cubeLevels[n/36], cubeLevels[(n/6)%6], cubeLevels[n%6]
	default:
		v := 8 + 10*(n-232)
		return v, v, v
	}
}

func dist(r1, g1, b1, r2, g2, b2 uint8) int {
	dr, dg, db := int(r1)-int(r2), int(g1)-int(g2), int(b1)-int(b2)
	return dr*dr + dg*dg + db*db
}

func nearestLevel(v uint8) int {
	best, bd := 0, 1<<30
	for i, l := range cubeLevels {
		d := int(v) - int(l)
		if d*d < bd {
			best, bd = i, d*d
		}
	}
	return best
}

// nearest256 picks the closest of the 6x6x6 cube (16-231) and the gray ramp (232-255).
func nearest256(r, g, b uint8) uint8 {
	ri, gi, bi := nearestLevel(r), nearestLevel(g), nearestLevel(b)
	cube := uint8(16 + 36*ri + 6*gi + bi)
	cd := dist(r, g, b, cubeLevels[ri], cubeLevels[gi], cubeLevels[bi])
	avg := (int(r) + int(g) + int(b)) / 3
	k := (avg - 8 + 5) / 10
	k = max(0, min(23, k))
	gv := uint8(8 + 10*k)
	if dist(r, g, b, gv, gv, gv) < cd {
		return uint8(232 + k)
	}
	return cube
}

func nearest16(r, g, b uint8) uint8 {
	best, bd := 0, 1<<30
	for i, p := range xterm16 {
		if d := dist(r, g, b, p[0], p[1], p[2]); d < bd {
			best, bd = i, d
		}
	}
	return uint8(best)
}

func sgr16(n uint8, bg bool) string {
	base := 30
	if bg {
		base = 40
	}
	if n >= 8 {
		base += 60
		n -= 8
	}
	return strconv.Itoa(base + int(n))
}

func sgrIndexed(n uint8, bg bool) string {
	if n < 16 {
		return sgr16(n, bg)
	}
	p := "38;5;"
	if bg {
		p = "48;5;"
	}
	return p + strconv.Itoa(int(n))
}

// sgr renders the color for the given mode ("" when empty or ModeNone).
func (c Color) sgr(m Mode, bg bool) string {
	if c.kind == kindNone || m == ModeNone {
		return ""
	}
	if c.kind == kindIndex {
		if m == Mode16 && c.idx >= 16 {
			return sgr16(nearest16(c.rgb()), bg)
		}
		return sgrIndexed(c.idx, bg)
	}
	switch m {
	case ModeTrue:
		p := "38;2;"
		if bg {
			p = "48;2;"
		}
		return p + strconv.Itoa(
			int(c.r),
		) + ";" + strconv.Itoa(
			int(c.g),
		) + ";" + strconv.Itoa(
			int(c.b),
		)
	case Mode256:
		return sgrIndexed(nearest256(c.r, c.g, c.b), bg)
	default:
		return sgr16(nearest16(c.r, c.g, c.b), bg)
	}
}
