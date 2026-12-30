package main

import (
	"strings"
	"testing"
)

const sample = `goos: darwin
pkg: github.com/Diaszano/csl/internal/app
BenchmarkRender-11           	   40290	     30000 ns/op	   30121 B/op	     488 allocs/op
BenchmarkRender-11           	   40290	     32000 ns/op	   30121 B/op	     488 allocs/op
BenchmarkRender-11           	   40290	     31000 ns/op	   30121 B/op	     488 allocs/op
BenchmarkRenderWithGit-8     	   18096	     65991.5 ns/op
PASS
ok  	github.com/Diaszano/csl/internal/app	2.511s
`

func TestParse(t *testing.T) {
	got := parse(strings.NewReader(sample))
	if len(got) != 2 || len(got["app.BenchmarkRender"]) != 3 ||
		got["app.BenchmarkRenderWithGit"][0] != 65991.5 {
		t.Fatalf("%v", got)
	}
}

func TestMedian(t *testing.T) {
	if m := median([]float64{3, 1, 2}); m != 2 {
		t.Fatal(m)
	}
	if m := median([]float64{4, 1, 3, 2}); m != 2.5 {
		t.Fatal(m)
	}
}

func TestCompareFailsAbove20Percent(t *testing.T) {
	base := map[string][]float64{"A": {100}, "B": {100}}
	head := map[string][]float64{"A": {119}, "B": {121}}
	rows, failed := compare(base, head, 1.20)
	if !failed || len(rows) != 2 || rows[0].fail || !rows[1].fail {
		t.Fatalf("%+v %v", rows, failed)
	}
	if _, failed := compare(base, map[string][]float64{"A": {80}, "B": {120}}, 1.20); failed {
		t.Fatal("120% exactly or faster must pass")
	}
}

func TestCompareIgnoresOneSided(t *testing.T) {
	rows, failed := compare(
		map[string][]float64{"Old": {1}, "S": {10}},
		map[string][]float64{"New": {1000}, "S": {10}},
		1.20,
	)
	if failed || len(rows) != 3 {
		t.Fatalf("%+v %v", rows, failed)
	}
}

func TestCompareFailsWithNothingShared(t *testing.T) {
	if _, failed := compare(map[string][]float64{"A": {1}}, map[string][]float64{}, 1.20); !failed {
		t.Fatal("an empty head (build failure) must fail")
	}
}

func TestParseKeysByPackage(t *testing.T) {
	out := "pkg: example.com/m/a\nBenchmarkX-8 10 100 ns/op\npkg: example.com/m/b\nBenchmarkX-8 10 900 ns/op\n"
	got := parse(strings.NewReader(out))
	if len(got) != 2 || got["a.BenchmarkX"][0] != 100 || got["b.BenchmarkX"][0] != 900 {
		t.Fatalf("%v", got)
	}
}
