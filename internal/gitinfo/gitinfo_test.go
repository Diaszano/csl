package gitinfo

import (
	"os"
	"path/filepath"
	"testing"

	git "github.com/go-git/go-git/v5"
)

func TestFindRepoFromSubdir(t *testing.T) {
	dir := initRepo(t)
	sub := filepath.Join(dir, "x", "y")
	os.MkdirAll(sub, 0o755)
	r, ok := FindRepo(sub)
	if !ok || r.Root != dir || r.GitDir != filepath.Join(dir, ".git") {
		t.Fatalf("got %+v %v", r, ok)
	}
}

func TestFindRepoNone(t *testing.T) {
	if _, ok := FindRepo(t.TempDir()); ok {
		t.Fatal("found a repo in an empty dir")
	}
	if _, ok := FindRepo(""); ok {
		t.Fatal("found a repo for an empty path")
	}
}

func TestFindRepoWorktreeFile(t *testing.T) {
	gitdir := t.TempDir()
	write(t, gitdir, "HEAD", "ref: refs/heads/feat/x\n")
	wt := t.TempDir()
	write(t, wt, ".git", "gitdir: "+gitdir+"\n")
	r, ok := FindRepo(wt)
	if !ok || r.Root != wt || r.GitDir != gitdir {
		t.Fatalf("got %+v %v", r, ok)
	}
	if h := r.Head(); h != "feat/x" {
		t.Fatalf("head %q", h)
	}
}

func TestFindRepoRelativeGitdir(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "real"), 0o755)
	wt := filepath.Join(root, "wt")
	os.MkdirAll(wt, 0o755)
	write(t, wt, ".git", "gitdir: ../real\n")
	r, ok := FindRepo(wt)
	if !ok || r.GitDir != filepath.Join(root, "real") {
		t.Fatalf("got %+v %v", r, ok)
	}
}

func TestHeadBranch(t *testing.T) {
	r, _ := FindRepo(initRepo(t))
	if h := r.Head(); h != "master" {
		t.Fatalf("head %q", h)
	}
}

func TestHeadDetached(t *testing.T) {
	dir := initRepo(t)
	write(t, filepath.Join(dir, ".git"), "HEAD", "0123456789abcdef0123456789abcdef01234567\n")
	r, _ := FindRepo(dir)
	if h := r.Head(); h != "0123456" {
		t.Fatalf("head %q", h)
	}
}

func TestKeyChangesWithIndex(t *testing.T) {
	dir := initRepo(t)
	r, _ := FindRepo(dir)
	before := r.Key()
	write(t, dir, "b.txt", "b")
	repo, _ := git.PlainOpen(dir)
	w, _ := repo.Worktree()
	if _, err := w.Add("b.txt"); err != nil {
		t.Fatal(err)
	}
	if after := r.Key(); after == before {
		t.Fatalf("key unchanged after add: %q", after)
	}
}

func TestParsePorcelain(t *testing.T) {
	head := "# branch.oid abc\n# branch.head main\n"
	cases := []struct {
		name string
		in   string
		want Status
	}{
		{"clean", head, Status{Known: true}},
		{
			"staged",
			head + "1 M. N... 100644 100644 100644 a b f\n",
			Status{Known: true, Dirty: true, Staged: 1},
		},
		{
			"modified",
			head + "1 .M N... 100644 100644 100644 a b f\n",
			Status{Known: true, Dirty: true, Modified: 1},
		},
		{
			"both",
			head + "2 RM N... 100644 100644 100644 a b R100 f\tg\n",
			Status{Known: true, Dirty: true, Staged: 1, Modified: 1},
		},
		{"untracked", head + "? x\n", Status{Known: true, Dirty: true, Untracked: 1}},
		{
			"unmerged",
			head + "u UU N... 1 2 3 4 a b c f\n",
			Status{Known: true, Dirty: true, Modified: 1},
		},
		{
			"ahead behind",
			head + "# branch.upstream origin/main\n# branch.ab +2 -1\n",
			Status{Known: true, Ahead: 2, Behind: 1},
		},
	}
	for _, c := range cases {
		if got := ParsePorcelain([]byte(c.in)); got != c.want {
			t.Errorf("%s: got %+v want %+v", c.name, got, c.want)
		}
	}
}
