package gitinfo

import (
	"bytes"
	"container/heap"
	"crypto/sha1"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/Diaszano/gocore/errorsx"
	"github.com/Diaszano/gocore/set"
	"github.com/go-git/go-billy/v5"
	"github.com/go-git/go-billy/v5/osfs"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/cache"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	gitconfig "github.com/go-git/go-git/v5/plumbing/format/config"
	"github.com/go-git/go-git/v5/plumbing/format/gitignore"
	"github.com/go-git/go-git/v5/plumbing/format/index"
	"github.com/go-git/go-git/v5/plumbing/storer"
	"github.com/go-git/go-git/v5/storage/filesystem"
	"github.com/go-git/go-git/v5/storage/filesystem/dotgit"
)

// nativeStatus computes what `git status` counts without the git binary. It uses only the
// low-level go-git packages (index, objects, ignore rules): the go-git porcelain package
// pulls in ssh and openpgp, which cost ~2 ms at every start of the binary.
//
// Known limits: content filters (autocrlf, LFS) are not applied, so such files can show as
// modified; renames are paired only when the content is identical; a changed submodule is
// not counted; core.excludesfile is read from ~/.gitconfig only. Repos it cannot read
// (SHA-256, reftable, split or sparse index, alternates) are an error: the bar then shows
// the branch alone.
func nativeStatus(r Repo) (Status, error) {
	common := commonDir(r.GitDir)
	cfg := readConfig(filepath.Join(common, "config"))
	ext := cfg.Section("extensions")
	if v := ext.Option("refstorage"); v != "" && v != "files" {
		return Status{}, errorsx.New("unsupported ref storage " + v)
	}
	if v := ext.Option("objectformat"); v != "" && v != "sha1" {
		return Status{}, errorsx.New("unsupported object format " + v)
	}
	core := cfg.Section("core")
	checkMode, checkLinks := core.Option("filemode") != "false", core.Option("symlinks") != "false"
	idx, err := readIndex(r.GitDir)
	if err != nil {
		return Status{}, err
	}
	store := openStore(r.GitDir, common)
	defer store.Close()

	tree := map[string]treeEntry{}
	switch head, err := storer.ResolveReference(store, plumbing.HEAD); {
	case err == nil:
		c, err := loadCommit(store, head.Hash())
		if err != nil {
			return Status{}, err
		}
		if err := flatten(store, c.tree, "", tree); err != nil {
			return Status{}, err
		}
	case !errors.Is(err, plumbing.ErrReferenceNotFound): // not found: no commit yet
		return Status{}, err
	}

	st := Status{Known: true}
	w := walker{root: r.Root, files: set.New[string](), dirs: set.New[string]()}
	stage0 := map[string]*index.Entry{}
	conflicted := set.New[string]()
	for _, e := range idx.Entries {
		w.files.Add(e.Name)
		for i := strings.IndexByte(e.Name, '/'); i >= 0; {
			w.dirs.Add(e.Name[:i])
			j := strings.IndexByte(e.Name[i+1:], '/')
			if j < 0 {
				break
			}
			i += j + 1
		}
		if e.Stage != 0 { // 1-3 are the sides of a merge conflict
			conflicted.Add(e.Name)
		} else {
			stage0[e.Name] = e
		}
	}
	st.Modified = len(conflicted)

	var added []plumbing.Hash
	for name, e := range stage0 {
		if e.IntentToAdd {
			st.Modified++
			continue
		}
		switch te, ok := tree[name]; {
		case !ok:
			added = append(added, e.Hash)
		case te.hash != e.Hash || te.mode != uint32(e.Mode):
			st.Staged++
		}
		if !e.SkipWorktree && e.Mode != filemode.Submodule &&
			worktreeChanged(r.Root, e, checkMode, checkLinks) {
			st.Modified++
		}
	}
	deleted := map[plumbing.Hash]int{}
	for name, te := range tree {
		if stage0[name] == nil && !conflicted.Contains(name) {
			deleted[te.hash]++
			st.Staged++
		}
	}
	for _, h := range added {
		if deleted[h] > 0 { // same content removed elsewhere: git shows one rename
			deleted[h]--
		} else {
			st.Staged++
		}
	}

	st.Untracked = w.scan(nil, basePatterns(common), false)
	st.Dirty = st.Staged+st.Modified+st.Untracked > 0
	st.Ahead, st.Behind = aheadBehind(store, r.GitDir, cfg)
	if b, err := os.ReadFile(filepath.Join(common, "logs", "refs", "stash")); err == nil {
		st.Stash = bytes.Count(b, []byte("\n"))
	}
	return st, nil
}

func openStore(gitDir, common string) *filesystem.Storage {
	fs := billy.Filesystem(osfs.New(gitDir))
	if common != gitDir {
		fs = dotgit.NewRepositoryFilesystem(osfs.New(gitDir), osfs.New(common))
	}
	return filesystem.NewStorage(fs, cache.NewObjectLRUDefault())
}

// commonDir is the main .git of a linked worktree (refs and objects live there), else gitDir.
func commonDir(gitDir string) string {
	b, err := os.ReadFile(filepath.Join(gitDir, "commondir"))
	if err != nil {
		return gitDir
	}
	c := strings.TrimSpace(string(b))
	if !filepath.IsAbs(c) {
		c = filepath.Join(gitDir, c)
	}
	return filepath.Clean(c)
}

func readIndex(gitDir string) (*index.Index, error) {
	idx := &index.Index{}
	f, err := os.Open(filepath.Join(gitDir, "index"))
	if errors.Is(err, os.ErrNotExist) {
		return idx, nil // nothing was ever added
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return idx, index.NewDecoder(f).Decode(idx)
}

// worktreeChanged compares a file with its index entry. checkMode and checkLinks are
// core.filemode and core.symlinks: off on filesystems without exec bits or symlinks.
func worktreeChanged(root string, e *index.Entry, checkMode, checkLinks bool) bool {
	p := filepath.Join(root, filepath.FromSlash(e.Name))
	fi, err := os.Lstat(p)
	if err != nil || fi.IsDir() {
		return true
	}
	link := fi.Mode()&os.ModeSymlink != 0
	if !link && !fi.Mode().IsRegular() {
		return true
	}
	if runtime.GOOS != "windows" { // Windows has no exec bit and checks links out as files
		if checkLinks && link != (e.Mode == filemode.Symlink) {
			return true
		}
		if checkMode && !link && (fi.Mode()&0o100 != 0) != (e.Mode == filemode.Executable) {
			return true
		}
	}
	if uint32(fi.Size()) != e.Size {
		return true
	}
	// Same size and mtime: unchanged, as git assumes. Some gits store whole seconds only.
	if mt := fi.ModTime(); mt.Equal(e.ModifiedAt) ||
		(e.ModifiedAt.Nanosecond() == 0 && mt.Unix() == e.ModifiedAt.Unix()) {
		return false
	}
	h := sha1.New()
	if link {
		s, err := os.Readlink(p)
		if err != nil {
			return true
		}
		h.Write([]byte("blob " + strconv.Itoa(len(s)) + "\x00" + s))
	} else {
		f, err := os.Open(p)
		if err != nil {
			return true
		}
		defer f.Close()
		h.Write([]byte("blob " + strconv.FormatInt(fi.Size(), 10) + "\x00"))
		if _, err := io.Copy(h, f); err != nil { // streamed: tracked files can be huge
			return true
		}
	}
	return !bytes.Equal(h.Sum(nil), e.Hash[:])
}

type treeEntry struct {
	hash plumbing.Hash
	mode uint32
}

func readObject(store *filesystem.Storage, h plumbing.Hash) ([]byte, error) {
	o, err := store.EncodedObject(plumbing.AnyObject, h)
	if err != nil {
		return nil, err
	}
	rd, err := o.Reader()
	if err != nil {
		return nil, err
	}
	defer rd.Close()
	return io.ReadAll(rd)
}

// flatten lists every file of a tree object as path -> entry.
func flatten(
	store *filesystem.Storage,
	h plumbing.Hash,
	prefix string,
	out map[string]treeEntry,
) error {
	if len(prefix) > 4096 { // a tree that contains itself (hashes are not verified)
		return errorsx.New("tree too deep at " + h.String())
	}
	b, err := readObject(store, h)
	if err != nil {
		return err
	}
	for len(b) > 0 { // "<octal mode> <name>\0<20-byte hash>"
		sp := bytes.IndexByte(b, ' ')
		nul := bytes.IndexByte(b, 0)
		if sp < 0 || nul < sp || len(b) < nul+21 {
			return errorsx.New("malformed tree " + h.String())
		}
		mode, err := strconv.ParseUint(string(b[:sp]), 8, 32)
		if err != nil {
			return err
		}
		name := prefix + string(b[sp+1:nul])
		var eh plumbing.Hash
		copy(eh[:], b[nul+1:nul+21])
		b = b[nul+21:]
		if mode == 0o40000 {
			if err := flatten(store, eh, name+"/", out); err != nil {
				return err
			}
			continue
		}
		out[name] = treeEntry{eh, uint32(mode)}
	}
	return nil
}

type commit struct {
	tree    plumbing.Hash
	parents []plumbing.Hash
	when    int64
}

func loadCommit(store *filesystem.Storage, h plumbing.Hash) (commit, error) {
	b, err := readObject(store, h)
	if err != nil {
		return commit{}, err
	}
	var c commit
	for len(b) > 0 {
		var line []byte
		line, b, _ = bytes.Cut(b, []byte("\n"))
		if len(line) == 0 {
			break // headers end at the blank line
		}
		k, v, _ := strings.Cut(string(line), " ")
		switch k {
		case "tree":
			c.tree = plumbing.NewHash(v)
		case "parent":
			c.parents = append(c.parents, plumbing.NewHash(v))
		case "committer":
			if f := strings.Fields(v); len(f) >= 2 {
				c.when, _ = strconv.ParseInt(f[len(f)-2], 10, 64)
			}
		}
	}
	return c, nil
}

// walker counts untracked paths the way git status does: one per file, or one per directory
// that holds no tracked file.
type walker struct {
	root        string
	files, dirs set.Set[string] // index paths, and every directory above them
}

// scan returns the untracked count under rel; with any it stops at the first one.
func (w *walker) scan(rel []string, ps []gitignore.Pattern, any bool) int {
	dir := filepath.Join(append([]string{w.root}, rel...)...)
	ps = append(ps[:len(ps):len(ps)], readIgnore(filepath.Join(dir, ".gitignore"), rel)...)
	m := gitignore.NewMatcher(ps)
	ents, _ := os.ReadDir(dir)
	n := 0
	for _, e := range ents {
		if e.Name() == ".git" {
			continue
		}
		path := append(rel[:len(rel):len(rel)], e.Name())
		key := strings.Join(path, "/")
		if w.files.Contains(key) || m.Match(path, e.IsDir()) {
			continue
		}
		switch {
		case !e.IsDir():
			n++
		case w.dirs.Contains(key):
			n += w.scan(path, ps, false)
		default:
			n += w.scan(path, ps, true)
		}
		if any && n > 0 {
			return 1
		}
	}
	return n
}

func readIgnore(file string, domain []string) (ps []gitignore.Pattern) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSuffix(l, "\r")
		if !strings.HasPrefix(l, "#") && strings.TrimSpace(l) != "" {
			ps = append(ps, gitignore.ParsePattern(l, domain))
		}
	}
	return ps
}

// basePatterns: the user's global ignore file, then the repo's info/exclude.
func basePatterns(common string) []gitignore.Pattern {
	var ps []gitignore.Pattern
	if home, err := os.UserHomeDir(); err == nil {
		global := filepath.Join(home, ".config", "git", "ignore")
		if x := os.Getenv("XDG_CONFIG_HOME"); x != "" { //nolint:env-root
			global = filepath.Join(x, "git", "ignore")
		}
		if v := readConfig(
			filepath.Join(home, ".gitconfig"),
		).Section("core").
			Option("excludesfile"); v != "" {
			if rest, ok := strings.CutPrefix(v, "~/"); ok {
				v = filepath.Join(home, rest)
			}
			global = v
		}
		ps = readIgnore(global, nil)
	}
	return append(ps, readIgnore(filepath.Join(common, "info", "exclude"), nil)...)
}

func readConfig(file string) *gitconfig.Config {
	cfg := gitconfig.New()
	if f, err := os.Open(file); err == nil {
		defer f.Close()
		gitconfig.NewDecoder(f).Decode(cfg)
	}
	return cfg
}

// aheadBehind compares the current branch with its configured upstream; 0, 0 when there is none.
func aheadBehind(
	store *filesystem.Storage,
	gitDir string,
	cfg *gitconfig.Config,
) (ahead, behind int) {
	head, _ := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	branch, ok := strings.CutPrefix(strings.TrimSpace(string(head)), "ref: refs/heads/")
	if !ok {
		return 0, 0
	}
	sub := cfg.Section("branch").Subsection(branch)
	remote, merge := sub.Option("remote"), sub.Option("merge")
	if remote == "" || merge == "" {
		return 0, 0
	}
	up := merge
	if remote != "." { // assumes the default fetch refspec
		up = "refs/remotes/" + remote + "/" + strings.TrimPrefix(merge, "refs/heads/")
	}
	a, err := storer.ResolveReference(store, plumbing.ReferenceName("refs/heads/"+branch))
	if err != nil {
		return 0, 0
	}
	b, err := storer.ResolveReference(store, plumbing.ReferenceName(up))
	if err != nil {
		return 0, 0
	}
	return paint(store, a.Hash(), b.Hash())
}

type queued struct {
	h    plumbing.Hash
	when int64
}

type commitQueue []queued // newest first

func (q commitQueue) Len() int           { return len(q) }
func (q commitQueue) Less(i, j int) bool { return q[i].when > q[j].when }
func (q commitQueue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *commitQueue) Push(x any)        { *q = append(*q, x.(queued)) }
func (q *commitQueue) Pop() any {
	old := *q
	x := old[len(old)-1]
	*q = old[:len(old)-1]
	return x
}

// paintLimit bounds the history walk; past it the counts are left at 0.
const paintLimit = 100000

// paint counts the commits reachable only from a (ahead) and only from b (behind). It walks
// both histories newest first, marking each commit with the sides that reach it. Dates are
// not reliable (equal or skewed), so a commit marked again after its visit is queued again,
// and the walk goes on while the queue holds anything as recent as a one-sided commit.
func paint(store *filesystem.Storage, a, b plumbing.Hash) (ahead, behind int) {
	if a == b {
		return 0, 0
	}
	const both = 3
	shallow := map[plumbing.Hash]bool{} // history is cut at these: their parents are not ours
	if hs, err := store.Shallow(); err == nil {
		for _, h := range hs {
			shallow[h] = true
		}
	}
	flags := map[plumbing.Hash]uint8{}
	commits := map[plumbing.Hash]commit{}
	inQueue, popped := map[plumbing.Hash]bool{}, map[plumbing.Hash]bool{}
	q := &commitQueue{}
	open := 0 // queued commits that still need work: one side only, or re-marked after a visit
	needs := func(h plumbing.Hash) bool { return flags[h] != both || popped[h] }
	mark := func(h plumbing.Hash, f uint8) bool {
		if flags[h]|f == flags[h] {
			return true
		}
		c, ok := commits[h]
		if !ok {
			var err error
			if c, err = loadCommit(store, h); err != nil {
				return false // missing object: not counted
			}
			if shallow[h] {
				c.parents = nil
			}
			commits[h] = c
		}
		if inQueue[h] && needs(h) {
			open--
		}
		flags[h] |= f
		if !inQueue[h] {
			inQueue[h] = true
			heap.Push(q, queued{h, c.when})
		}
		if needs(h) {
			open++
		}
		return true
	}
	if !mark(a, 1) || !mark(b, 2) {
		return 0, 0
	}
	oldest := int64(math.MaxInt64) // date of the oldest one-sided commit visited
	for steps := 0; q.Len() > 0 && (open > 0 || (*q)[0].when >= oldest); steps++ {
		if steps > paintLimit {
			return 0, 0
		}
		it := heap.Pop(q).(queued)
		h := it.h
		if needs(h) {
			open--
		}
		if flags[h] != both {
			oldest = min(oldest, it.when)
		}
		inQueue[h], popped[h] = false, true
		for _, p := range commits[h].parents {
			mark(p, flags[h])
		}
	}
	for _, f := range flags {
		switch f {
		case 1:
			ahead++
		case 2:
			behind++
		}
	}
	return ahead, behind
}
