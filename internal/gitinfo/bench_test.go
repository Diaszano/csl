package gitinfo

import (
	"fmt"
	"testing"
	"time"
)

func benchRepo(b *testing.B) string {
	dir := initRepo(b)
	for i := range 50 {
		write(b, dir, fmt.Sprintf("f%d.txt", i), "x")
	}
	return dir
}

func BenchmarkFetchWarm(b *testing.B) {
	dir := benchRepo(b)
	o := Options{CacheDir: b.TempDir(), Timeout: time.Second, TTL: time.Hour, Now: time.Now()}
	Fetch(dir, o)
	for b.Loop() {
		Fetch(dir, o)
	}
}

func BenchmarkFetchCold(b *testing.B) {
	dir := benchRepo(b)
	o := Options{CacheDir: b.TempDir(), Timeout: time.Second, TTL: 0, Now: time.Now()}
	for b.Loop() {
		Fetch(dir, o)
	}
}
