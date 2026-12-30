package gitinfo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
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
	token, ok := acquire(lock, now())
	if !ok {
		return nil
	}
	defer func() { // only our own lock: after a takeover it belongs to another refresher
		if b, err := os.ReadFile(lock); err == nil && string(b) == token {
			os.Remove(lock)
		}
	}()

	key := r.Key() // read before computing: a change during the run invalidates the entry
	ctx, cancel := context.WithTimeout(context.Background(), refreshLimit)
	defer cancel()
	t := time.Now() //nolint:clock-seam
	st, err := computeFn(ctx, r)
	if err != nil {
		st = Status{} // stored anyway, so renders stop respawning for a repo that always fails
	}
	if serr := cache.Store(
		cacheDir,
		name+".json",
		entry{key, now(), time.Since(t), st}, //nolint:clock-seam
	); err == nil {
		err = serr
	}
	return err
}

// acquire creates the lock and returns the token written into it.
func acquire(lock string, now time.Time) (string, bool) {
	nanos := time.Now().UnixNano() //nolint:clock-seam
	token := strconv.Itoa(os.Getpid()) + "-" + strconv.FormatInt(nanos, 36)
	for try := 0; try < 2; try++ {
		f, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			_, err = f.WriteString(token)
			f.Close()
			if err != nil {
				os.Remove(lock) // a lock without our token would never be released
			}
			return token, err == nil
		}
		if lockHeld(lock, now) || !steal(lock, now) {
			return "", false
		}
	}
	return "", false
}

// steal removes an orphaned lock. Two refreshers can both see the same orphan: the rename
// lets only one take it, and a lock that turns out to be fresh (the other one already
// replaced the orphan) is put back.
func steal(lock string, now time.Time) bool {
	tmp := staleName(lock)
	if os.Rename(lock, tmp) != nil {
		return false
	}
	defer os.Remove(tmp)
	if lockHeld(tmp, now) {
		os.Link(tmp, lock) // fails if a new lock exists already, which is fine
		return false
	}
	return true
}

// Spawn starts `<this binary> __git-refresh <root>` detached from the render, so Claude Code
// cancelling the render does not kill it. Errors are ignored: the next render retries.
func Spawn(root string) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	cmd := refreshCommand(exe, root)
	if cmd == nil {
		return
	}
	cmd.SysProcAttr = detached()
	if cmd.Start() == nil {
		cmd.Process.Release()
	}
}

// staleName ends in .tmp so cache.Prune removes it if a refresher dies mid-steal.
func staleName(lock string) string { return lock + "." + strconv.Itoa(os.Getpid()) + ".tmp" }

// refreshCommand is nil for a Go test binary: re-running it would run the tests again.
func refreshCommand(exe, root string) *exec.Cmd {
	if strings.HasSuffix(strings.TrimSuffix(exe, ".exe"), ".test") {
		return nil
	}
	return exec.Command(exe, "__git-refresh", root)
}
