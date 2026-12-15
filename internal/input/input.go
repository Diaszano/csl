// Package input reads the session JSON Claude Code sends to the status line.
// Every accessor is tolerant: a missing, null or wrongly typed field is
// reported as absent instead of failing.
package input

import (
	"encoding/json"
	"io"
	"strings"
)

// Session holds the decoded JSON object.
type Session struct {
	root map[string]any
}

// Decode never returns nil: empty, invalid or non-object JSON yields an empty session.
func Decode(r io.Reader) *Session {
	var root map[string]any
	if err := json.NewDecoder(r).Decode(&root); err != nil || root == nil {
		root = map[string]any{}
	}
	return &Session{root: root}
}

// Get walks a dot-separated path. null counts as absent.
func (s *Session) Get(path string) (any, bool) {
	var cur any = s.root
	for k := range strings.SplitSeq(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		if cur, ok = m[k]; !ok {
			return nil, false
		}
	}
	return cur, cur != nil
}

func (s *Session) Str(path string) (string, bool) {
	v, ok := s.Get(path)
	str, isStr := v.(string)
	return str, ok && isStr
}

func (s *Session) Num(path string) (float64, bool) {
	v, ok := s.Get(path)
	n, isNum := v.(float64)
	return n, ok && isNum
}

func (s *Session) Bool(path string) (bool, bool) {
	v, ok := s.Get(path)
	b, isBool := v.(bool)
	return b, ok && isBool
}
