package segment

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Diaszano/gocore/errorsx"
	"github.com/Diaszano/gocore/ptr"

	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/render"
)

// hostname and goos are replaced by tests and by the browser preview.
var hostname, goos = os.Hostname, runtime.GOOS

const defaultRotatorInterval = 5 // seconds

// buildPromptCache reads prompt_cache.* tolerantly: the field names are not pinned by
// Claude Code's docs, so several spellings are accepted and every part is optional.
//
//	state:   "state" or "status" (string, lowercased), else "warm" (bool),
//	         else derived from the expiry (warm while it is in the future)
//	hit:     "hit_ratio" or "hit_rate" (0-1, shown as a percentage) or "hit_percentage" (0-100)
//	expires: "expires_in_seconds", "expires_in" or "ttl_seconds" (seconds left), or
//	         "expires_at" (unix seconds, unix milliseconds or an RFC 3339 string)
func buildPromptCache(c *Context, s *config.Segment) (Result, bool) {
	const p = "prompt_cache."
	r := Result{}

	state, _ := firstStr(c, s, p+"state", p+"status")
	state = strings.ToLower(state)
	if state == "" {
		if warm, ok := c.In.Bool(p + "warm"); ok {
			state = "cold"
			if warm {
				state = "warm"
			}
		}
	}

	hit := ""
	for _, k := range []string{"hit_ratio", "hit_rate", "hit_percentage"} {
		if v, ok := c.In.Num(p + k); ok {
			if k != "hit_percentage" {
				v *= 100
			}
			r.Num, r.HasNum = v, true
			hit = strconv.Itoa(clampPct(v+0.5)) + "%"
			break
		}
	}

	expires := ""
	if left, ok := cacheSecondsLeft(c); ok {
		if left > 0 && left < 1e8 { // beyond ~3 years is not a real expiry
			expires = HumanDuration(left * 1000)
		}
		if state == "" {
			state = "cold"
			if left > 0 {
				state = "warm"
			}
		}
	}

	if state == "" && hit == "" && expires == "" {
		if !s.ShowEmpty {
			return Result{}, false
		}
		state = "cold"
	}
	r.Key = state
	r.Vals = map[string]string{
		"value":   words(state, hit, expires),
		"state":   state,
		"hit":     hit,
		"expires": expires,
	}
	return r, true
}

func cacheSecondsLeft(c *Context) (float64, bool) {
	const p = "prompt_cache."
	for _, k := range []string{"expires_in_seconds", "expires_in", "ttl_seconds"} {
		if v, ok := c.In.Num(p + k); ok {
			return v, true
		}
	}
	if v, ok := c.In.Num(p + "expires_at"); ok {
		if v > 1e12 { // milliseconds
			v /= 1000
		}
		return v - float64(c.Now.Unix()), true
	}
	if v, ok := c.In.Str(p + "expires_at"); ok {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			return t.Sub(c.Now).Seconds(), true
		}
	}
	return 0, false
}

// buildRotator shows one child per interval, with no state: the index comes from the clock
// and counts only the children that are visible now, so a hidden child never leaves a blank slot.
func buildRotator(c *Context, s *config.Segment) (Result, bool) {
	var visible [][]render.Span
	for i := range s.Children {
		if it, ok := Render(c, &s.Children[i]); ok {
			visible = append(visible, it.Spans)
		}
	}
	if len(visible) == 0 {
		return Result{}, false
	}
	interval := defaultRotatorInterval
	if ptr.ValueOr(s.Interval, 0) > 0 {
		interval = *s.Interval
	}
	n := int64(len(visible))
	i := (c.Now.Unix()/int64(interval)%n + n) % n // + n: a clock before 1970 must not index below zero
	return Result{Spans: visible[i]}, true
}

// validateOptions checks the options that only some types use.
func validateOptions(s *config.Segment) error {
	if s.Interval != nil && *s.Interval <= 0 {
		return errorsx.Errorf(
			"%s: interval must be greater than 0 seconds, got %d",
			s.Type,
			*s.Interval,
		)
	}
	switch s.Type {
	case "rotator":
		if len(s.Children) == 0 {
			return errorsx.Errorf("rotator: needs at least one segment in children")
		}
	case "host":
		if s.Mode != "" && s.Mode != "short" && s.Mode != "full" {
			return errorsx.Errorf("host: mode must be \"short\" or \"full\", got %q", s.Mode)
		}
	}
	return nil
}

func init() {
	Register("added_dirs", "+{value} dirs", func(c *Context, s *config.Segment) (Result, bool) {
		v, _ := c.In.Get("workspace.added_dirs")
		dirs, _ := v.([]any)
		if len(dirs) == 0 && !s.ShowEmpty {
			return Result{}, false
		}
		return Result{
			Vals:   val(strconv.Itoa(len(dirs))),
			Num:    float64(len(dirs)),
			HasNum: true,
		}, true
	})

	Register("prompt_cache", "{value}", buildPromptCache)

	Register("host", "{value}", func(c *Context, s *config.Segment) (Result, bool) {
		h, err := hostname()
		if s.Mode != "full" {
			h, _, _ = strings.Cut(h, ".")
		}
		h = Sanitize(h)
		return Result{Vals: val(h), Key: h}, (err == nil && h != "") || s.ShowEmpty
	})

	// shortcut: reads only the environment; add os/user if a real setup has none of these set.
	Register("user", "{value}", func(c *Context, s *config.Segment) (Result, bool) {
		u := ""
		if c.Env != nil {
			for _, k := range []string{"USER", "USERNAME", "LOGNAME"} {
				if u = Sanitize(c.Env(k)); u != "" {
					break
				}
			}
		}
		return Result{Vals: val(u), Key: u}, u != "" || s.ShowEmpty
	})

	Register("os", "{value}", func(*Context, *config.Segment) (Result, bool) {
		return Result{Vals: val(goos), Key: goos}, true
	})

	Register("rotator", "", buildRotator)
}
