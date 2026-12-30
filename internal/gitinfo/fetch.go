package gitinfo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"time"

	"github.com/Diaszano/csl/internal/cache"
)

// lockTTL: a younger lock means a refresher is running; an older one is orphaned.
// It must outlast refreshLimit, or a refresher still at work would look orphaned.
const lockTTL = refreshLimit + 30*time.Second

type entry struct {
	Key    string        `json:"key"`
	At     time.Time     `json:"at"`
	Took   time.Duration `json:"took"`
	Status Status        `json:"status"`
}

// Options control one Fetch. Spawn starts the detached refresher for a repo root.
type Options struct {
	CacheDir   string
	Timeout    time.Duration
	TTL        time.Duration
	Background bool
	Spawn      func(root string)
	Now        time.Time
}

// base names the cache files of a repo: base+".json" holds the entry, base+".lock" the lock.
func base(root string) string {
	h := sha256.Sum256([]byte(root))
	return "git-" + hex.EncodeToString(h[:8])
}

// Fetch returns the git status for dir; false when dir is not in a repo. It never waits
// longer than o.Timeout: on timeout it serves the last cached status (Stale) or the branch alone,
// and starts the background refresher.
func Fetch(dir string, o Options) (Status, bool) {
	r, ok := FindRepo(dir)
	if !ok {
		return Status{}, false
	}
	branch, key, name := r.Head(), r.Key(), base(r.Root)
	var e entry
	have := cache.Load(o.CacheDir, name+".json", &e)
	if have && e.Key == key && o.Now.Sub(e.At) < o.TTL {
		e.Status.Branch = branch
		return e.Status, true
	}
	// A repo whose last status took longer than the timeout goes straight to the refresher.
	if !have || e.Took <= o.Timeout {
		ctx, cancel := context.WithTimeout(context.Background(), o.Timeout)
		t := time.Now() //nolint:clock-seam
		st, err := computeFn(ctx, r)
		took := time.Since(t)        //nolint:clock-seam
		timedOut := ctx.Err() != nil // exec reports a killed git as "signal: killed", not the ctx error
		cancel()
		if !timedOut {
			// Success, or a failure a refresher would only repeat (dubious ownership, broken
			// gitdir): store it so the TTL limits retries. A failure is stored with Known false.
			if err != nil {
				st = Status{}
			}
			cache.Store(o.CacheDir, name+".json", entry{key, o.Now, took, st})
			st.Branch = branch
			return st, true
		}
	}
	if o.Background && o.Spawn != nil && !lockHeld(filepath.Join(o.CacheDir, name+".lock"), o.Now) {
		o.Spawn(r.Root)
	}
	if have {
		e.Status.Branch, e.Status.Stale = branch, true
		return e.Status, true
	}
	return Status{Branch: branch}, true
}

func lockHeld(path string, now time.Time) bool {
	fi, err := os.Stat(path)
	return err == nil && now.Sub(fi.ModTime()) < lockTTL
}
