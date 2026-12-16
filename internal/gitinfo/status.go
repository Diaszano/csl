package gitinfo

import (
	"bufio"
	"bytes"
	"strconv"
	"strings"
)

// Status is what the git segment shows. Known is false when only the branch could be read.
type Status struct {
	Branch    string `json:"branch,omitempty"`
	Known     bool   `json:"known"`
	Dirty     bool   `json:"dirty"`
	Stale     bool   `json:"-"`
	Staged    int    `json:"staged"`
	Modified  int    `json:"modified"`
	Untracked int    `json:"untracked"`
	Ahead     int    `json:"ahead"`
	Behind    int    `json:"behind"`
	Stash     int    `json:"stash,omitempty"`
}

// ParsePorcelain reads `git status --porcelain=v2 --branch`. Branch is left empty: it comes from HEAD.
func ParsePorcelain(b []byte) Status {
	st := Status{Known: true}
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "# branch.ab "):
			f := strings.Fields(line[len("# branch.ab "):])
			if len(f) == 2 {
				st.Ahead, _ = strconv.Atoi(strings.TrimPrefix(f[0], "+"))
				st.Behind, _ = strconv.Atoi(strings.TrimPrefix(f[1], "-"))
			}
		case strings.HasPrefix(line, "# stash "):
			st.Stash, _ = strconv.Atoi(line[len("# stash "):])
		case strings.HasPrefix(line, "#"), line == "":
		case line[0] == '1' || line[0] == '2':
			st.Dirty = true
			if len(line) >= 4 {
				if line[2] != '.' {
					st.Staged++
				}
				if line[3] != '.' {
					st.Modified++
				}
			}
		case line[0] == 'u':
			st.Dirty = true
			st.Modified++
		case line[0] == '?':
			st.Dirty = true
			st.Untracked++
		}
	}
	return st
}
