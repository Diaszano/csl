package segment

import (
	"testing"

	"github.com/Diaszano/csl/internal/config"
)

func TestIdentity(t *testing.T) {
	js := `{"model":{"display_name":"Opus 5.5"},"thinking":{"enabled":true},"effort":{"level":"high"},"fast_mode":true,
	"workspace":{"current_dir":"/home/u/code/csl","project_dir":"/home/u/code","repo":{"host":"github.com","owner":"Diaszano","name":"csl"}},
	"session_id":"0123456789abcdef","version":"2.1.90","output_style":{"name":"default"},"vim":{"mode":"INSERT"},
	"pr":{"number":42,"url":"https://github.com/Diaszano/csl/pull/42","review_state":"approved","kind":"mr"}}`
	c := ctx(js)
	c.Env = func(k string) string {
		if k == "HOME" {
			return "/home/u"
		}
		return ""
	}
	cases := []struct {
		seg  config.Segment
		want string
	}{
		{config.Segment{Type: "model"}, "Opus 5.5"},
		{config.Segment{Type: "effort"}, "high"},
		{config.Segment{Type: "fast"}, "⚡fast"},
		{config.Segment{Type: "dir"}, "csl"},
		{config.Segment{Type: "dir", Mode: "full"}, "/home/u/code/csl"},
		{config.Segment{Type: "dir", Mode: "home"}, "~/code/csl"},
		{config.Segment{Type: "dir", Mode: "last", N: 2}, "code/csl"},
		{config.Segment{Type: "project_dir"}, "code"},
		{config.Segment{Type: "repo"}, "Diaszano/csl"},
		{config.Segment{Type: "session"}, "01234567"},
		{config.Segment{Type: "version"}, "v2.1.90"},
		{config.Segment{Type: "output_style", Mode: "always"}, "default"},
		{config.Segment{Type: "vim"}, "INSERT"},
		{config.Segment{Type: "pr"}, "!42"},
		{config.Segment{Type: "pr", Format: "{value} {state}"}, "!42 approved"},
		{config.Segment{Type: "time", Layout: "2006"}, "1970"},
	}
	for _, k := range cases {
		it, ok := Render(c, &k.seg)
		if !ok || text(it) != k.want {
			t.Errorf("%s: %q %v", k.seg.Type, text(it), ok)
		}
	}
	if _, ok := Render(c, &config.Segment{Type: "output_style"}); ok {
		t.Error("default style must hide")
	}
	it, _ := Render(c, &config.Segment{Type: "pr", Link: "auto"})
	if it.Spans[0].Link != "https://github.com/Diaszano/csl/pull/42" {
		t.Error("pr link")
	}
	it, _ = Render(c, &config.Segment{Type: "repo", Link: "auto"})
	if it.Spans[0].Link != "https://github.com/Diaszano/csl" {
		t.Error("repo link")
	}
	off := ctx(`{"thinking":{"enabled":false},"effort":{"level":"high"},"fast_mode":false}`)
	for _, ty := range []string{"effort", "fast", "pr", "repo", "vim", "worktree", "agent"} {
		if _, ok := Render(off, &config.Segment{Type: ty}); ok {
			t.Errorf("%s must hide", ty)
		}
	}
}

func TestDirFallbacks(t *testing.T) {
	it, ok := Render(ctx(`{"cwd":"/a/b/"}`), &config.Segment{Type: "dir"})
	if !ok || text(it) != "b" {
		t.Fatalf("cwd fallback with trailing slash: %q %v", text(it), ok)
	}
	it, _ = Render(ctx(`{"model":{"id":"claude-x"}}`), &config.Segment{Type: "model"})
	if text(it) != "claude-x" {
		t.Fatal("model id fallback")
	}
	it, _ = Render(
		ctx(`{"workspace":{"git_worktree":"/r/.worktrees/feat-x"}}`),
		&config.Segment{Type: "worktree"},
	)
	if text(it) != "feat-x" {
		t.Fatal("worktree fallback")
	}
	it, _ = Render(
		ctx(`{"session_name":"my chat","session_id":"abcdefghij"}`),
		&config.Segment{Type: "session"},
	)
	if text(it) != "my chat" {
		t.Fatal("session name wins over id")
	}
}
