package gitinfo

import (
	"bytes"
	"compress/zlib"
	"encoding/hex"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5/plumbing"
)

// gitCmd runs the real git in dir with a hermetic identity and config.
func gitCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
		"GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func put(t *testing.T, dir, name, body string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// newRepo: branch main, one commit with a.txt, b.txt and dir/c.txt.
func newRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitCmd(t, dir, "init", "-q", "-b", "main")
	put(t, dir, "a.txt", "a\n")
	put(t, dir, "b.txt", "b\n")
	put(t, dir, "dir/c.txt", "c\n")
	gitCmd(t, dir, "add", ".")
	gitCmd(t, dir, "commit", "-q", "-m", "init")
	return dir
}

// TestNativeMatchesGit: the built-in status must count what `git status` counts.
func TestNativeMatchesGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("needs git to compare against")
	}
	t.Setenv("HOME", t.TempDir()) // no user gitconfig or global ignore
	t.Setenv("XDG_CONFIG_HOME", "")
	cases := map[string]func(t *testing.T, dir string) string{
		"clean": nil,
		"modified": func(t *testing.T, d string) string {
			put(t, d, "a.txt", "changed\n")
			return ""
		},
		"modified same size": func(t *testing.T, d string) string {
			put(t, d, "a.txt", "z\n")
			return ""
		},
		"touched only": func(t *testing.T, d string) string {
			put(t, d, "a.txt", "a\n")
			return ""
		},
		"deleted": func(t *testing.T, d string) string {
			os.Remove(filepath.Join(d, "b.txt"))
			return ""
		},
		"staged new, modified and deleted": func(t *testing.T, d string) string {
			put(t, d, "new.txt", "n\n")
			put(t, d, "a.txt", "changed\n")
			gitCmd(t, d, "add", "new.txt", "a.txt")
			gitCmd(t, d, "rm", "-q", "b.txt")
			return ""
		},
		"staged then modified again": func(t *testing.T, d string) string {
			put(t, d, "a.txt", "one\n")
			gitCmd(t, d, "add", "a.txt")
			put(t, d, "a.txt", "two two\n")
			return ""
		},
		"staged rename": func(t *testing.T, d string) string {
			gitCmd(t, d, "mv", "a.txt", "renamed.txt")
			return ""
		},
		"untracked file and dir": func(t *testing.T, d string) string {
			put(t, d, "u.txt", "u")
			put(t, d, "newdir/x.txt", "x")
			put(t, d, "newdir/sub/y.txt", "y")
			put(t, d, "dir/inside.txt", "i")
			os.MkdirAll(filepath.Join(d, "emptydir"), 0o755)
			return ""
		},
		"ignored": func(t *testing.T, d string) string {
			put(t, d, ".gitignore", "*.log\n/build/\n!keep.log\n")
			put(t, d, "dir/.gitignore", "local.tmp\n")
			gitCmd(t, d, "add", ".gitignore", "dir/.gitignore")
			gitCmd(t, d, "commit", "-q", "-m", "ignore")
			put(t, d, "x.log", "x")
			put(t, d, "keep.log", "k")
			put(t, d, "build/out.bin", "o")
			put(t, d, "dir/local.tmp", "t")
			put(t, d, "dir/deep/y.log", "y")
			put(t, d, ".git/info/exclude", "secret.txt\n")
			put(t, d, "secret.txt", "s")
			return ""
		},
		"unborn": func(t *testing.T, d string) string {
			n := t.TempDir()
			gitCmd(t, n, "init", "-q", "-b", "main")
			put(t, n, "s.txt", "s")
			put(t, n, "u.txt", "u")
			gitCmd(t, n, "add", "s.txt")
			return n
		},
		"detached": func(t *testing.T, d string) string {
			gitCmd(t, d, "checkout", "-q", "--detach")
			put(t, d, "a.txt", "changed\n")
			return ""
		},
		"worktree": func(t *testing.T, d string) string {
			w := filepath.Join(t.TempDir(), "wt")
			gitCmd(t, d, "worktree", "add", "-q", "-b", "side", w)
			put(t, w, "a.txt", "changed\n")
			put(t, w, "n.txt", "n")
			gitCmd(t, w, "add", "n.txt")
			return w
		},
		"ahead and behind": func(t *testing.T, d string) string {
			origin := filepath.Join(t.TempDir(), "origin.git")
			gitCmd(t, d, "clone", "-q", "--bare", d, origin)
			clone := filepath.Join(t.TempDir(), "clone")
			gitCmd(t, d, "clone", "-q", origin, clone)
			// one commit lands upstream, two are made locally
			put(t, d, "up.txt", "u")
			gitCmd(t, d, "add", "up.txt")
			gitCmd(t, d, "commit", "-q", "-m", "up")
			gitCmd(t, d, "push", "-q", origin, "main")
			for _, n := range []string{"l1.txt", "l2.txt"} {
				put(t, clone, n, n)
				gitCmd(t, clone, "add", n)
				gitCmd(t, clone, "commit", "-q", "-m", n)
			}
			gitCmd(t, clone, "fetch", "-q")
			gitCmd(t, clone, "pack-refs", "--all") // refs must resolve from packed-refs too
			return clone
		},
		"packed objects": func(t *testing.T, d string) string {
			gitCmd(t, d, "gc", "-q")
			put(t, d, "a.txt", "changed\n")
			gitCmd(t, d, "add", "a.txt")
			return ""
		},
		"stash": func(t *testing.T, d string) string {
			put(t, d, "a.txt", "changed\n")
			gitCmd(t, d, "stash", "-q")
			put(t, d, "b.txt", "changed\n")
			gitCmd(t, d, "stash", "-q")
			return ""
		},
		"conflict": func(t *testing.T, d string) string {
			gitCmd(t, d, "checkout", "-q", "-b", "other")
			put(t, d, "a.txt", "other\n")
			gitCmd(t, d, "commit", "-q", "-am", "other")
			gitCmd(t, d, "checkout", "-q", "main")
			put(t, d, "a.txt", "main\n")
			gitCmd(t, d, "commit", "-q", "-am", "main")
			exec.Command("git", "-C", d, "merge", "-q", "other").Run() // conflicts: non-zero exit
			return ""
		},
	}
	if runtime.GOOS != "windows" {
		cases["mode and symlink"] = func(t *testing.T, d string) string {
			os.Symlink("a.txt", filepath.Join(d, "link"))
			gitCmd(t, d, "add", "link")
			gitCmd(t, d, "commit", "-q", "-m", "link")
			os.Chmod(filepath.Join(d, "b.txt"), 0o755)
			os.Remove(filepath.Join(d, "link"))
			os.Symlink("b.txt", filepath.Join(d, "link"))
			return ""
		}
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			dir := newRepo(t)
			if setup != nil {
				if other := setup(t, dir); other != "" {
					dir = other
				}
			}
			r, ok := FindRepo(dir)
			if !ok {
				t.Fatal("no repo")
			}
			want := ParsePorcelain(
				[]byte(
					gitCmd(
						t,
						dir,
						"--no-optional-locks",
						"status",
						"--porcelain=v2",
						"--branch",
						"--show-stash",
					),
				),
			)
			got, err := nativeStatus(r)
			if err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Fatalf(
					"\n got %+v\nwant %+v\n%s",
					got,
					want,
					gitCmd(t, dir, "status", "--short", "--branch"),
				)
			}
		})
	}
}

func TestParsePorcelainStash(t *testing.T) {
	if st := ParsePorcelain([]byte("# branch.oid abc\n# stash 3\n")); st.Stash != 3 || st.Dirty {
		t.Fatalf("%+v", st)
	}
}

func TestNativeBrokenRepoIsAnError(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, ".git"), 0o755)
	os.WriteFile(filepath.Join(dir, ".git", "index"), []byte("not an index"), 0o644)
	r, _ := FindRepo(dir)
	if st, err := nativeStatus(r); err == nil || st.Known {
		t.Fatalf("%+v %v", st, err)
	}
}

// The binary must not link the go-git porcelain package: it costs ~2 ms at every start.
func TestBinaryDoesNotLinkGoGitPorcelain(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "github.com/Diaszano/csl/cmd/csl").Output()
	if err != nil {
		t.Skip(err)
	}
	for _, bad := range []string{"github.com/go-git/go-git/v5\n", "ProtonMail", "golang.org/x/crypto/ssh"} {
		if strings.Contains(string(out), bad) {
			t.Errorf("cmd/csl links %q", strings.TrimSpace(bad))
		}
	}
}

func needGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("needs git")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
}

func native(t *testing.T, dir string) (Status, error) {
	t.Helper()
	r, ok := FindRepo(dir)
	if !ok {
		t.Fatal("no repo")
	}
	return nativeStatus(r)
}

// A tree that lists itself must end in an error, not in endless recursion.
func TestNativeSelfReferentialTree(t *testing.T) {
	needGit(t)
	dir := newRepo(t)
	tree := strings.TrimSpace(gitCmd(t, dir, "rev-parse", "HEAD^{tree}"))
	raw, _ := hex.DecodeString(tree)
	body := append([]byte("40000 d\x00"), raw...)
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	fmt.Fprintf(zw, "tree %d\x00", len(body))
	zw.Write(body)
	zw.Close()
	obj := filepath.Join(dir, ".git", "objects", tree[:2], tree[2:])
	os.Chmod(obj, 0o644)
	if err := os.WriteFile(obj, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if st, err := native(t, dir); err == nil {
		t.Fatalf("no error: %+v", st)
	}
}

func TestNativeRejectsUnsupportedFormats(t *testing.T) {
	needGit(t)
	for _, kv := range []string{"extensions.refstorage=reftable", "extensions.objectformat=sha256"} {
		dir := newRepo(t)
		k, v, _ := strings.Cut(kv, "=")
		gitCmd(t, dir, "config", k, v)
		if st, err := native(t, dir); err == nil {
			t.Errorf("%s: no error, would report %+v", kv, st)
		}
	}
}

func TestNativeHonorsFilemodeFalse(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no exec bit")
	}
	needGit(t)
	dir := newRepo(t)
	gitCmd(t, dir, "config", "core.filemode", "false")
	os.Chmod(filepath.Join(dir, "a.txt"), 0o755)
	if st, err := native(t, dir); err != nil || st.Dirty {
		t.Fatalf("%+v %v", st, err)
	}
}

// Same second everywhere: the walk cannot rely on commit dates to order the history.
func TestPaintWithEqualTimestamps(t *testing.T) {
	needGit(t)
	t.Setenv("GIT_AUTHOR_DATE", "2026-01-01T00:00:00Z")
	t.Setenv("GIT_COMMITTER_DATE", "2026-01-01T00:00:00Z")
	dir := newRepo(t)
	rnd := rand.New(rand.NewSource(7))
	heads := []string{"main"}
	for i := 0; i < 24; i++ {
		from := heads[rnd.Intn(len(heads))]
		name := fmt.Sprintf("b%d", i)
		gitCmd(t, dir, "checkout", "-q", "-b", name, from)
		if other := heads[rnd.Intn(len(heads))]; other != from && rnd.Intn(3) == 0 {
			gitCmd(t, dir, "merge", "-q", "--no-ff", "--no-edit", "-s", "ours", other)
		} else {
			gitCmd(t, dir, "commit", "-q", "--allow-empty", "-m", name)
		}
		heads = append(heads, name)
	}
	r, _ := FindRepo(dir)
	store := openStore(r.GitDir, commonDir(r.GitDir))
	defer store.Close()
	hash := func(ref string) plumbing.Hash {
		return plumbing.NewHash(strings.TrimSpace(gitCmd(t, dir, "rev-parse", ref)))
	}
	for i := 0; i < 60; i++ {
		a, b := heads[rnd.Intn(len(heads))], heads[rnd.Intn(len(heads))]
		var wantA, wantB int
		fmt.Sscan(gitCmd(t, dir, "rev-list", "--left-right", "--count", a+"..."+b), &wantA, &wantB)
		if gotA, gotB := paint(store, hash(a), hash(b)); gotA != wantA || gotB != wantB {
			t.Fatalf("%s...%s: got +%d -%d, git says +%d -%d", a, b, gotA, gotB, wantA, wantB)
		}
	}
}

func TestPaintShallowClone(t *testing.T) {
	needGit(t)
	dir := newRepo(t)
	for _, n := range []string{"x", "y"} {
		put(t, dir, n, n)
		gitCmd(t, dir, "add", n)
		gitCmd(t, dir, "commit", "-q", "-m", n)
	}
	clone := filepath.Join(t.TempDir(), "shallow")
	gitCmd(t, dir, "clone", "-q", "--depth", "1", "file://"+dir, clone)
	put(t, dir, "z", "z")
	gitCmd(t, dir, "add", "z")
	gitCmd(t, dir, "commit", "-q", "-m", "z")
	put(t, clone, "local", "l")
	gitCmd(t, clone, "add", "local")
	gitCmd(t, clone, "commit", "-q", "-m", "local")
	gitCmd(t, clone, "fetch", "-q", "--depth", "1")
	want := ParsePorcelain([]byte(gitCmd(t, clone, "status", "--porcelain=v2", "--branch")))
	if st, err := native(
		t,
		clone,
	); err != nil || st.Ahead != want.Ahead ||
		st.Behind != want.Behind {
		t.Fatalf(
			"got +%d -%d, git says +%d -%d (%v)",
			st.Ahead,
			st.Behind,
			want.Ahead,
			want.Behind,
			err,
		)
	}
}
