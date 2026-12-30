// Package gitinfo reads the git state of the session's directory for the git segment.
package gitinfo

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Repo is a working tree root and the git dir that holds its HEAD and index.
type Repo struct {
	Root, GitDir string
}

// FindRepo walks up from dir to the first ".git": a directory, or a file with
// "gitdir: <path>" (worktrees, submodules).
func FindRepo(dir string) (Repo, bool) {
	if dir == "" {
		return Repo{}, false
	}
	for d := filepath.Clean(dir); ; {
		p := filepath.Join(d, ".git")
		if fi, err := os.Stat(p); err == nil {
			if fi.IsDir() {
				return Repo{Root: d, GitDir: p}, true
			}
			if b, err := os.ReadFile(p); err == nil {
				if g, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir:"); ok {
					g = strings.TrimSpace(g)
					if !filepath.IsAbs(g) {
						g = filepath.Join(d, g)
					}
					return Repo{Root: d, GitDir: filepath.Clean(g)}, true
				}
			}
		}
		parent := filepath.Dir(d)
		if parent == d {
			return Repo{}, false
		}
		d = parent
	}
}

// Head is the branch name, or the 7-character hash on a detached HEAD; "" if unreadable.
func (r Repo) Head() string {
	b, err := os.ReadFile(filepath.Join(r.GitDir, "HEAD"))
	if err != nil {
		return ""
	}
	s := strings.TrimSpace(string(b))
	if ref, ok := strings.CutPrefix(s, "ref:"); ok {
		ref = strings.TrimSpace(ref)
		if br, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
			return br
		}
		return strings.TrimPrefix(ref, "refs/")
	}
	if len(s) > 7 {
		s = s[:7]
	}
	return s
}

// Key changes whenever HEAD or the index changes; it validates cached status.
func (r Repo) Key() string {
	head, _ := os.ReadFile(filepath.Join(r.GitDir, "HEAD"))
	idx := "-"
	if fi, err := os.Stat(filepath.Join(r.GitDir, "index")); err == nil {
		idx = strconv.FormatInt(
			fi.ModTime().UnixNano(),
			10,
		) + ":" + strconv.FormatInt(
			fi.Size(),
			10,
		)
	}
	return strings.TrimSpace(string(head)) + "|" + idx
}
