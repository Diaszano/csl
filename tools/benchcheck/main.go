// Command benchcheck compares two `go test -bench` outputs and fails when a benchmark
// got slower than the allowed ratio. CI runs base and head on the same machine.
//
//	benchcheck -base base.txt -head head.txt [-max 1.20]
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var line = regexp.MustCompile(`^(Benchmark\S+?)(?:-\d+)?\s+\d+\s+([0-9.]+) ns/op`)

func parse(r io.Reader) map[string][]float64 {
	out := map[string][]float64{}
	sc := bufio.NewScanner(r)
	pkg := "" // last path element of the package being reported: names repeat across packages
	for sc.Scan() {
		if p, ok := strings.CutPrefix(sc.Text(), "pkg: "); ok {
			pkg = path.Base(strings.TrimSpace(p)) + "."
			continue
		}
		m := line.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		if v, err := strconv.ParseFloat(m[2], 64); err == nil {
			out[pkg+m[1]] = append(out[pkg+m[1]], v)
		}
	}
	return out
}

func median(v []float64) float64 {
	s := slices.Sorted(slices.Values(v))
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

type row struct {
	name       string
	base, head float64 // median ns/op; 0 when missing on that side
	fail       bool
}

func compare(base, head map[string][]float64, maxRatio float64) ([]row, bool) {
	names := map[string]bool{}
	for k := range base {
		names[k] = true
	}
	for k := range head {
		names[k] = true
	}
	var rows []row
	shared := 0
	for _, n := range slices.Sorted(maps.Keys(names)) {
		r := row{name: n}
		if v, ok := base[n]; ok {
			r.base = median(v)
		}
		if v, ok := head[n]; ok {
			r.head = median(v)
		}
		if r.base > 0 && r.head > 0 {
			shared++
			if r.head/r.base > maxRatio {
				r.fail = true
			}
		}
		rows = append(rows, r)
	}
	// Nothing to compare means a side failed to build or run: fail rather than pass silently.
	failed := shared == 0
	for _, r := range rows {
		failed = failed || r.fail
	}
	return rows, failed
}

func load(path string) (map[string][]float64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parse(f), nil
}

func main() {
	basePath := flag.String("base", "", "bench output of the base branch")
	headPath := flag.String("head", "", "bench output of the change")
	maxRatio := flag.Float64("max", 1.20, "largest allowed head/base time ratio")
	flag.Parse()
	base, err := load(*basePath)
	if err == nil {
		var head map[string][]float64
		if head, err = load(*headPath); err == nil {
			rows, failed := compare(base, head, *maxRatio)
			for _, r := range rows {
				status := "ok"
				switch {
				case r.base == 0 || r.head == 0:
					status = "only on one side"
				case r.fail:
					status = "REGRESSION"
				}
				ratio := ""
				if r.base > 0 && r.head > 0 {
					ratio = fmt.Sprintf("%.2fx", r.head/r.base)
				}
				fmt.Printf("%-40s %12.0f %12.0f %7s  %s\n", r.name, r.base, r.head, ratio, status)
			}
			if failed {
				fmt.Printf(
					"benchmarks regressed more than %.0f%%, or none ran on both sides\n",
					(*maxRatio-1)*100,
				)
				os.Exit(1)
			}
			return
		}
	}
	fmt.Fprintln(os.Stderr, "benchcheck:", err)
	os.Exit(2)
}
