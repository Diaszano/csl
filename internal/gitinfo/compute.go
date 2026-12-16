package gitinfo

import (
	"context"
	"os/exec"
	"time"

	git "github.com/go-git/go-git/v5"
)

// computeFn is Compute; tests swap it.
var computeFn = Compute

// Compute reads the working tree status. The git binary is used when present (faster on big
// repos, uses fsmonitor); otherwise go-git, so git is never required.
func Compute(ctx context.Context, r Repo) (Status, error) {
	if bin, err := exec.LookPath("git"); err == nil {
		cmd := exec.CommandContext(ctx, bin, "--no-optional-locks", "-C", r.Root,
			"status", "--porcelain=v2", "--branch")
		// Children of git (submodule status) inherit the pipes; without WaitDelay Output
		// would wait for them long after git itself was killed.
		cmd.WaitDelay = 20 * time.Millisecond
		out, err := cmd.Output()
		if err != nil {
			return Status{}, err
		}
		return ParsePorcelain(out), nil
	}
	type result struct {
		st  Status
		err error
	}
	ch := make(chan result, 1) // buffered: the goroutine never blocks if we time out
	go func() {
		st, err := goGitStatus(r)
		ch <- result{st, err}
	}()
	select {
	case res := <-ch:
		return res.st, res.err
	case <-ctx.Done():
		return Status{}, ctx.Err()
	}
}

// goGitStatus has no ahead/behind: go-git has no cheap upstream comparison.
func goGitStatus(r Repo) (Status, error) {
	repo, err := git.PlainOpenWithOptions(r.Root, &git.PlainOpenOptions{EnableDotGitCommonDir: true})
	if err != nil {
		return Status{}, err
	}
	w, err := repo.Worktree()
	if err != nil {
		return Status{}, err
	}
	files, err := w.Status()
	if err != nil {
		return Status{}, err
	}
	st := Status{Known: true}
	for _, f := range files {
		switch {
		case f.Worktree == git.Untracked:
			st.Untracked++
		default:
			if f.Staging != git.Unmodified {
				st.Staged++
			}
			if f.Worktree != git.Unmodified {
				st.Modified++
			}
		}
	}
	st.Dirty = st.Staged+st.Modified+st.Untracked > 0
	return st, nil
}
