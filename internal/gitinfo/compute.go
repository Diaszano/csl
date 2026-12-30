package gitinfo

import (
	"context"
	"os/exec"
	"time"

	"github.com/Diaszano/gocore/errorsx"
)

// computeFn is Compute; tests swap it.
var computeFn = Compute

// Compute reads the working tree status. The git binary is used when present (faster on big
// repos, uses fsmonitor); otherwise the built-in reader, so git is never required.
func Compute(ctx context.Context, r Repo) (Status, error) {
	if bin, err := exec.LookPath("git"); err == nil {
		cmd := exec.CommandContext(ctx, bin, "--no-optional-locks", "-C", r.Root,
			"status", "--porcelain=v2", "--branch", "--show-stash")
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
		defer func() { // a panic here would escape the render's own recover
			if p := recover(); p != nil {
				ch <- result{Status{}, errorsx.Errorf("git status: %v", p)}
			}
		}()
		st, err := nativeStatus(r)
		ch <- result{st, err}
	}()
	select {
	case res := <-ch:
		return res.st, res.err
	case <-ctx.Done():
		return Status{}, ctx.Err()
	}
}
