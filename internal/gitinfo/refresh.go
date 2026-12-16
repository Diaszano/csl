package gitinfo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/Diaszano/csl/internal/cache"
)

// refreshLimit is the hard limit of one background status computation.
const refreshLimit = 60 * time.Second

// Refresh computes the status of the repo at root without the render timeout and stores it.
// Only one refresher runs per repo: the lock is created with O_EXCL; an orphaned lock
// (older than 60 s) is replaced once.
func Refresh(root, cacheDir string, now func() time.Time) error {
	r, ok := FindRepo(root)
	if !ok {
		return nil
	}
	name := base(r.Root)
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return err
	}
	lock := filepath.Join(cacheDir, name+".lock")
	if !acquire(lock, now()) {
		return nil
	}
	defer os.Remove(lock)

	key := r.Key() // read before computing: a change during the run invalidates the entry
	ctx, cancel := context.WithTimeout(context.Background(), refreshLimit)
	defer cancel()
	t := time.Now()
	st, err := computeFn(ctx, r)
	if err != nil {
		st = Status{} // stored anyway, so renders stop respawning for a repo that always fails
	}
	if serr := cache.Store(cacheDir, name+".json", entry{key, now(), time.Since(t), st}); err == nil {
		err = serr
	}
	return err
}

func acquire(lock string, now time.Time) bool {
	for try := 0; try < 2; try++ {
		f, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			f.Close()
			return true
		}
		if lockHeld(lock, now) {
			return false
		}
		os.Remove(lock) // orphan
	}
	return false
}

// Spawn starts `<this binary> __git-refresh <root>` detached from the render, so Claude Code
// cancelling the render does not kill it. Errors are ignored: the next render retries.
func Spawn(root string) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(exe, "__git-refresh", root)
	cmd.SysProcAttr = detached()
	if cmd.Start() == nil {
		cmd.Process.Release()
	}
}
