package gitinfo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Diaszano/csl/internal/cache"
)

func TestComputeCleanAndDirty(t *testing.T) {
	testCompute(t)
}

func TestComputeGoGitFallback(t *testing.T) {
	t.Setenv("PATH", "")
	testCompute(t)
}

func testCompute(t *testing.T) {
	t.Helper()
	dir := initRepo(t)
	r, _ := FindRepo(dir)
	st, err := Compute(context.Background(), r)
	if err != nil || !st.Known || st.Dirty {
		t.Fatalf("clean: %+v %v", st, err)
	}
	write(t, dir, "b.txt", "b")
	st, err = Compute(context.Background(), r)
	if err != nil || !st.Dirty || st.Untracked != 1 {
		t.Fatalf("dirty: %+v %v", st, err)
	}
}

// stub replaces computeFn for one test and counts its calls.
func stub(t *testing.T, fn func(ctx context.Context) (Status, error)) *atomic.Int32 {
	t.Helper()
	var n atomic.Int32
	old := computeFn
	computeFn = func(ctx context.Context, _ Repo) (Status, error) {
		n.Add(1)
		return fn(ctx)
	}
	t.Cleanup(func() { computeFn = old })
	return &n
}

func blockUntilDone(ctx context.Context) (Status, error) {
	<-ctx.Done()
	return Status{}, ctx.Err()
}

func opts(t *testing.T, spawns *atomic.Int32) Options {
	return Options{
		CacheDir:   t.TempDir(),
		Timeout:    20 * time.Millisecond,
		TTL:        5 * time.Second,
		Background: true,
		Spawn:      func(string) { spawns.Add(1) },
		Now:        time.Now(),
	}
}

func storeEntry(t *testing.T, o Options, dir string, e entry) {
	t.Helper()
	r, _ := FindRepo(dir)
	if err := cache.Store(o.CacheDir, base(r.Root)+".json", e); err != nil {
		t.Fatal(err)
	}
}

func TestFetchUsesFreshCache(t *testing.T) {
	n := stub(t, func(context.Context) (Status, error) { return Status{Known: true}, nil })
	var spawns atomic.Int32
	o := opts(t, &spawns)
	dir := initRepo(t)
	Fetch(dir, o)
	st, ok := Fetch(dir, o)
	if !ok || n.Load() != 1 || st.Branch != "master" || !st.Known {
		t.Fatalf("calls=%d st=%+v", n.Load(), st)
	}
}

func TestFetchTimeoutServesStaleAndSpawns(t *testing.T) {
	stub(t, blockUntilDone)
	var spawns atomic.Int32
	o := opts(t, &spawns)
	dir := initRepo(t)
	storeEntry(
		t,
		o,
		dir,
		entry{Key: "old", At: o.Now.Add(-time.Hour), Status: Status{Known: true, Dirty: true}},
	)
	st, ok := Fetch(dir, o)
	if !ok || !st.Stale || !st.Known || !st.Dirty || st.Branch != "master" || spawns.Load() != 1 {
		t.Fatalf("st=%+v spawns=%d", st, spawns.Load())
	}
}

func TestFetchNoCacheTimeoutBranchOnly(t *testing.T) {
	stub(t, blockUntilDone)
	var spawns atomic.Int32
	st, ok := Fetch(initRepo(t), opts(t, &spawns))
	if !ok || st.Known || st.Branch != "master" {
		t.Fatalf("st=%+v", st)
	}
}

func TestFetchSlowRepoSkipsInline(t *testing.T) {
	n := stub(t, func(context.Context) (Status, error) { return Status{Known: true}, nil })
	var spawns atomic.Int32
	o := opts(t, &spawns)
	dir := initRepo(t)
	storeEntry(
		t,
		o,
		dir,
		entry{Key: "old", At: o.Now, Took: time.Second, Status: Status{Known: true}},
	)
	st, _ := Fetch(dir, o)
	if n.Load() != 0 || spawns.Load() != 1 || !st.Stale {
		t.Fatalf("calls=%d spawns=%d st=%+v", n.Load(), spawns.Load(), st)
	}
}

func TestFetchNoSpawnWhenLockFresh(t *testing.T) {
	stub(t, blockUntilDone)
	var spawns atomic.Int32
	o := opts(t, &spawns)
	dir := initRepo(t)
	r, _ := FindRepo(dir)
	write(t, o.CacheDir, base(r.Root)+".lock", "")
	Fetch(dir, o)
	if spawns.Load() != 0 {
		t.Fatal("spawned while a fresh lock exists")
	}
}

func TestFetchNoBackground(t *testing.T) {
	stub(t, blockUntilDone)
	var spawns atomic.Int32
	o := opts(t, &spawns)
	o.Background = false
	Fetch(initRepo(t), o)
	if spawns.Load() != 0 {
		t.Fatal("spawned with background refresh off")
	}
}

func TestFetchNotARepo(t *testing.T) {
	var spawns atomic.Int32
	o := opts(t, &spawns)
	if _, ok := Fetch(t.TempDir(), o); ok {
		t.Fatal("ok outside a repo")
	}
	if files, _ := os.ReadDir(o.CacheDir); len(files) != 0 {
		t.Fatalf("cache touched: %v", files)
	}
}

func TestRefreshWritesCacheAndLock(t *testing.T) {
	stub(t, func(context.Context) (Status, error) { return Status{Known: true, Dirty: true}, nil })
	dir, cdir := initRepo(t), t.TempDir()
	if err := Refresh(dir, cdir, time.Now); err != nil {
		t.Fatal(err)
	}
	r, _ := FindRepo(dir)
	var e entry
	if !cache.Load(cdir, base(r.Root)+".json", &e) || !e.Status.Dirty || e.Key != r.Key() {
		t.Fatalf("entry %+v", e)
	}
	if _, err := os.Stat(filepath.Join(cdir, base(r.Root)+".lock")); !os.IsNotExist(err) {
		t.Fatal("lock left behind")
	}
}

func TestRefreshSkipsWhenLocked(t *testing.T) {
	n := stub(t, func(context.Context) (Status, error) { return Status{Known: true}, nil })
	dir, cdir := initRepo(t), t.TempDir()
	r, _ := FindRepo(dir)
	write(t, cdir, base(r.Root)+".lock", "")
	Refresh(dir, cdir, time.Now)
	if n.Load() != 0 {
		t.Fatal("computed while locked")
	}
}

func TestRefreshStealsOrphanLock(t *testing.T) {
	n := stub(t, func(context.Context) (Status, error) { return Status{Known: true}, nil })
	dir, cdir := initRepo(t), t.TempDir()
	r, _ := FindRepo(dir)
	lock := filepath.Join(cdir, base(r.Root)+".lock")
	write(t, cdir, base(r.Root)+".lock", "")
	old := time.Now().Add(-2 * time.Minute)
	os.Chtimes(lock, old, old)
	Refresh(dir, cdir, time.Now)
	if n.Load() != 1 {
		t.Fatal("orphan lock not recovered")
	}
}

func TestComputeTimeoutDoesNotWaitForGitChildren(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script stand-in for git")
	}
	bin := t.TempDir()
	// A git whose child keeps stdout/stderr open (like submodule status) long after git is killed.
	write(t, bin, "git", "#!/bin/sh\n/bin/sleep 3 &\nwait\n")
	os.Chmod(filepath.Join(bin, "git"), 0o755)
	t.Setenv("PATH", bin)
	r, _ := FindRepo(initRepo(t))
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	Compute(ctx, r)
	if d := time.Since(start); d > time.Second {
		t.Fatalf("Compute returned after %s", d)
	}
}

func TestFetchFailingStatusNoSpawnAndBackoff(t *testing.T) {
	n := stub(
		t,
		func(context.Context) (Status, error) { return Status{}, errors.New("dubious ownership") },
	)
	var spawns atomic.Int32
	o := opts(t, &spawns)
	dir := initRepo(t)
	st, ok := Fetch(dir, o)
	Fetch(dir, o)
	if !ok || st.Known || st.Branch != "master" || spawns.Load() != 0 || n.Load() != 1 {
		t.Fatalf("st=%+v spawns=%d calls=%d", st, spawns.Load(), n.Load())
	}
}

func TestRefreshStoresFailure(t *testing.T) {
	stub(t, func(context.Context) (Status, error) { return Status{}, errors.New("boom") })
	dir, cdir := initRepo(t), t.TempDir()
	Refresh(dir, cdir, time.Now)
	r, _ := FindRepo(dir)
	var e entry
	if !cache.Load(cdir, base(r.Root)+".json", &e) || e.Status.Known || e.Key != r.Key() {
		t.Fatalf("entry %+v", e)
	}
}

func TestRefreshLeavesALockItNoLongerOwns(t *testing.T) {
	dir, cdir := initRepo(t), t.TempDir()
	r, _ := FindRepo(dir)
	lock := filepath.Join(cdir, base(r.Root)+".lock")
	// Another refresher took the lock over while this one was computing.
	stub(t, func(context.Context) (Status, error) {
		os.WriteFile(lock, []byte("someone else"), 0o644)
		return Status{Known: true}, nil
	})
	Refresh(dir, cdir, time.Now)
	if b, _ := os.ReadFile(lock); string(b) != "someone else" {
		t.Fatalf("foreign lock removed or changed: %q", b)
	}
}

func TestLockOutlivesTheRefreshLimit(t *testing.T) {
	if lockTTL <= refreshLimit {
		t.Fatalf(
			"a refresher still inside its %v limit would look orphaned after %v",
			refreshLimit,
			lockTTL,
		)
	}
}

func TestAcquireDoesNotStealAFreshLock(t *testing.T) {
	lock := filepath.Join(t.TempDir(), "x.lock")
	os.WriteFile(lock, []byte("live"), 0o644)
	// The caller judged it orphaned from an old stat; by now it is a live lock again.
	if steal(lock, time.Now()) {
		t.Fatal("stole a live lock")
	}
	if b, _ := os.ReadFile(lock); string(b) != "live" {
		t.Fatalf("live lock lost: %q", b)
	}
}

func TestRefreshCommandRefusesTestBinaries(t *testing.T) {
	for _, exe := range []string{"/tmp/go-build1/gitinfo.test", `C:\t\csl.test.exe`} {
		if refreshCommand(exe, "/repo") != nil {
			t.Errorf("%s would re-run the test binary", exe)
		}
	}
	if c := refreshCommand(
		"/usr/local/bin/csl",
		"/repo",
	); c == nil || c.Args[1] != "__git-refresh" ||
		c.Args[2] != "/repo" {
		t.Fatalf("%v", c)
	}
}

func TestStealLeavesOnlyPrunableFiles(t *testing.T) {
	dir := t.TempDir()
	lock := filepath.Join(dir, "git-abc.lock")
	os.WriteFile(lock, nil, 0o644)
	old := time.Now().Add(-time.Hour)
	os.Chtimes(lock, old, old)
	if name := staleName(
		lock,
	); !strings.HasPrefix(filepath.Base(name), "git-") ||
		!strings.HasSuffix(name, ".tmp") {
		t.Fatalf("%s is not a name cache.Prune removes", name)
	}
	if !steal(lock, time.Now()) {
		t.Fatal("orphan not stolen")
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}
