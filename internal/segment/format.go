package segment

import (
	"strconv"
	"strings"

	"github.com/Diaszano/csl/internal/config"
)

func clampPct(v float64) int { return max(0, min(100, int(v))) }

// Bar draws pct (clamped to 0-100) as width cells; integer math, rounded to the nearest cell.
func Bar(pct float64, b config.Bar) string {
	n := (clampPct(pct)*b.Width + 50) / 100
	return strings.Repeat(b.Filled, n) + strings.Repeat(b.Empty, max(b.Width-n, 0))
}

// HumanDuration formats milliseconds as "42s", "3m 5s", "3m", "1h 20m" or "1h".
func HumanDuration(ms float64) string {
	t := max(int(ms/1000), 0)
	if t < 60 {
		return strconv.Itoa(t) + "s"
	}
	m, s := t/60, t%60
	if m < 60 {
		if s > 0 {
			return strconv.Itoa(m) + "m " + strconv.Itoa(s) + "s"
		}
		return strconv.Itoa(m) + "m"
	}
	h, mm := m/60, m%60
	if mm > 0 {
		return strconv.Itoa(h) + "h " + strconv.Itoa(mm) + "m"
	}
	return strconv.Itoa(h) + "h"
}

func oneDecimal(v float64) string {
	return strings.TrimSuffix(strconv.FormatFloat(v, 'f', 1, 64), ".0")
}

// Compact abbreviates counts: 999, 12.3k, 1.5M.
func Compact(n float64) string {
	switch {
	case n < 1000:
		return strconv.Itoa(int(n))
	case n < 999950:
		return oneDecimal(n/1000) + "k"
	default:
		return oneDecimal(n/1e6) + "M"
	}
}
