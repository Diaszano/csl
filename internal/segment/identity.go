package segment

import (
	"strconv"
	"strings"

	"github.com/Diaszano/csl/internal/config"
)

func val(v string) map[string]string { return map[string]string{"value": v} }

// firstStr returns the first present string among paths (sanitized). Missing is
// present-but-empty only when s.ShowEmpty.
func firstStr(c *Context, s *config.Segment, paths ...string) (string, bool) {
	for _, p := range paths {
		if v, ok := c.In.Str(p); ok {
			return Sanitize(v), true
		}
	}
	return "", s.ShowEmpty
}

func strSegment(name, format string, paths ...string) {
	Register(name, format, func(c *Context, s *config.Segment) (Result, bool) {
		v, ok := firstStr(c, s, paths...)
		return Result{Vals: val(v), Key: v}, ok
	})
}

func lastElem(p string) string {
	p = strings.TrimRight(p, `/\`)
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		p = p[i+1:]
	}
	return p
}

func formatDir(c *Context, s *config.Segment, p string) string {
	switch s.Mode {
	case "full":
		return p
	case "home":
		if h := strings.TrimRight(c.Env("HOME"), "/"); h != "" {
			if p == h {
				return "~"
			}
			if rest, ok := strings.CutPrefix(p, h+"/"); ok {
				return "~/" + rest
			}
		}
		return p
	case "last":
		n := s.N
		if n <= 0 {
			n = 2
		}
		parts := strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' })
		if len(parts) > n {
			parts = parts[len(parts)-n:]
		}
		return strings.Join(parts, "/")
	}
	if b := lastElem(p); b != "" {
		return b
	}
	return p
}

func dirSegment(name string, paths ...string) {
	Register(name, "{value}", func(c *Context, s *config.Segment) (Result, bool) {
		p, ok := firstStr(c, s, paths...)
		if !ok {
			return Result{}, false
		}
		return Result{Vals: val(formatDir(c, s, p))}, true
	})
}

func init() {
	strSegment("model", "{value}", "model.display_name", "model.id")
	strSegment("version", "v{value}", "version")
	strSegment("vim", "{value}", "vim.mode")
	strSegment("agent", "{value}", "agent.name")
	dirSegment("dir", "workspace.current_dir", "cwd")
	dirSegment("project_dir", "workspace.project_dir")

	Register("effort", "{value}", func(c *Context, s *config.Segment) (Result, bool) {
		if on, _ := c.In.Bool("thinking.enabled"); !on {
			return Result{}, false
		}
		v, ok := firstStr(c, s, "effort.level")
		return Result{Vals: val(v)}, ok && v != ""
	})

	Register("fast", "{value}", func(c *Context, s *config.Segment) (Result, bool) {
		if on, _ := c.In.Bool("fast_mode"); !on {
			return Result{}, false
		}
		label := s.Text
		if label == "" {
			label = "⚡fast"
		}
		return Result{Vals: val(label)}, true
	})

	Register("session", "{value}", func(c *Context, s *config.Segment) (Result, bool) {
		if v, ok := firstStr(c, s, "session_name"); ok && v != "" {
			return Result{Vals: val(v)}, true
		}
		id, ok := firstStr(c, s, "session_id")
		return Result{Vals: val(id[:min(8, len(id))])}, ok
	})

	Register("output_style", "{value}", func(c *Context, s *config.Segment) (Result, bool) {
		v, ok := firstStr(c, s, "output_style.name")
		if v == "default" && s.Mode != "always" {
			return Result{}, false
		}
		return Result{Vals: val(v)}, ok
	})

	Register("worktree", "{value}", func(c *Context, s *config.Segment) (Result, bool) {
		if v, ok := firstStr(c, s, "worktree.name"); ok && v != "" {
			return Result{Vals: val(v)}, true
		}
		p, ok := firstStr(c, s, "workspace.git_worktree")
		return Result{Vals: val(lastElem(p))}, ok
	})

	Register("repo", "{value}", func(c *Context, s *config.Segment) (Result, bool) {
		host, _ := firstStr(c, s, "workspace.repo.host")
		owner, okO := firstStr(c, s, "workspace.repo.owner")
		name, okN := firstStr(c, s, "workspace.repo.name")
		if !okO || !okN || owner == "" || name == "" {
			return Result{}, false
		}
		r := Result{
			Vals: map[string]string{
				"value": owner + "/" + name,
				"owner": owner,
				"name":  name,
				"host":  host,
			},
		}
		if host != "" {
			r.Link = "https://" + host + "/" + owner + "/" + name
		}
		return r, true
	})

	Register("pr", "{value}", func(c *Context, s *config.Segment) (Result, bool) {
		n, ok := c.In.Num("pr.number")
		if !ok {
			return Result{}, false
		}
		mark := "#"
		if kind, _ := c.In.Str("pr.kind"); kind == "mr" {
			mark = "!"
		}
		state, _ := firstStr(c, s, "pr.review_state")
		url, _ := c.In.Str("pr.url")
		return Result{
			Vals: map[string]string{
				"value": mark + strconv.FormatFloat(n, 'f', -1, 64),
				"state": state,
			},
			Key:  state,
			Link: url,
		}, true
	})

	Register("time", "{value}", func(c *Context, s *config.Segment) (Result, bool) {
		layout := s.Layout
		if layout == "" {
			layout = "15:04"
		}
		return Result{Vals: val(c.Now.Format(layout))}, true
	})
}
