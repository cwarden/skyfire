// Command compare parses HTML files with package eshtml and compares the
// result with reference JSON written by eshtml/testdata/dump-html.js.
//
// Usage:
//
//	go run ./eshtml/internal/compare -ref DIR [-root DIR] [-list FILE] [-n N] file...
//
// For each file, the reference is read from DIR/<path relative to root>.json.
// The Go output, wrapped as {"ast": ...} or {"error": {"message": ...}}, is
// compared byte for byte with the reference; for a file that differs, the
// tool prints the first differing JSON paths. A summary counts the files by
// result.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/octoberswimmer/skyfire/eshtml"
)

func main() {
	refDir := flag.String("ref", "", "directory of reference JSON files")
	root := flag.String("root", ".", "directory that file paths are relative to")
	list := flag.String("list", "", "file with one input path per line")
	maxDiffs := flag.Int("n", 3, "differences to print per file")
	flag.Parse()

	files := flag.Args()
	if *list != "" {
		f, err := os.Open(*list)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		s := bufio.NewScanner(f)
		for s.Scan() {
			if line := strings.TrimSpace(s.Text()); line != "" {
				files = append(files, line)
			}
		}
		f.Close()
	}

	counts := map[string]int{}
	var slowest time.Duration
	slowestFile := ""
	for _, file := range files {
		path := file
		if !filepath.IsAbs(path) {
			path = filepath.Join(*root, file)
		}
		rel, err := filepath.Rel(*root, path)
		if err != nil {
			rel = file
		}
		src, err := os.ReadFile(path)
		if err != nil {
			counts["unreadable"]++
			continue
		}
		start := time.Now()
		program, perr := eshtml.Parse(strings.TrimPrefix(string(src), "\uFEFF"))
		if d := time.Since(start); d > slowest {
			slowest, slowestFile = d, rel
		}
		want, err := os.ReadFile(filepath.Join(*refDir, rel+".json"))
		if err != nil {
			counts["no reference"]++
			continue
		}
		var got []byte
		if perr != nil {
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetEscapeHTML(false)
			_ = enc.Encode(map[string]any{"error": map[string]string{"message": perr.Error()}})
			got = bytes.TrimSpace(buf.Bytes())
		} else {
			ast, _ := program.MarshalJSON()
			got = append(append([]byte(`{"ast":`), ast...), '}')
		}
		if bytes.Equal(bytes.TrimSpace(want), got) {
			counts["identical"]++
			continue
		}
		var a, b any
		if err := json.Unmarshal(want, &a); err != nil {
			fmt.Printf("%s: invalid reference: %v\n", rel, err)
			counts["invalid reference"]++
			continue
		}
		if err := json.Unmarshal(got, &b); err != nil {
			fmt.Printf("%s: invalid output: %v\n", rel, err)
			counts["invalid output"]++
			continue
		}
		var diffs []string
		diff("", a, b, &diffs, *maxDiffs)
		if len(diffs) == 0 {
			counts["equal values, different bytes"]++
			fmt.Printf("%s: equal values, different bytes\n", rel)
			continue
		}
		counts["different"]++
		fmt.Printf("%s:\n  %s\n", rel, strings.Join(diffs, "\n  "))
	}
	var keys []string
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("%s: %d\n", k, counts[k])
	}
	fmt.Printf("slowest parse: %s (%s)\n", slowest, slowestFile)
}

func diff(path string, want, got any, out *[]string, max int) {
	if len(*out) >= max {
		return
	}
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			*out = append(*out, fmt.Sprintf("%s: want object, got %s", path, short(got)))
			return
		}
		var keys []string
		for k := range w {
			keys = append(keys, k)
		}
		for k := range g {
			if _, ok := w[k]; !ok {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			wv, wok := w[k]
			gv, gok := g[k]
			switch {
			case !gok:
				*out = append(*out, fmt.Sprintf("%s.%s: missing, want %s", path, k, short(wv)))
			case !wok:
				*out = append(*out, fmt.Sprintf("%s.%s: unexpected %s", path, k, short(gv)))
			default:
				diff(path+"."+k, wv, gv, out, max)
			}
			if len(*out) >= max {
				return
			}
		}
	case []any:
		g, ok := got.([]any)
		if !ok {
			*out = append(*out, fmt.Sprintf("%s: want array, got %s", path, short(got)))
			return
		}
		for i := 0; i < len(w) && i < len(g); i++ {
			diff(fmt.Sprintf("%s[%d]", path, i), w[i], g[i], out, max)
			if len(*out) >= max {
				return
			}
		}
		if len(w) != len(g) {
			*out = append(*out, fmt.Sprintf("%s: length %d, want %d", path, len(g), len(w)))
		}
	default:
		if !reflect.DeepEqual(want, got) {
			*out = append(*out, fmt.Sprintf("%s: got %s, want %s", path, short(got), short(want)))
		}
	}
}

func short(v any) string {
	b, _ := json.Marshal(v)
	if len(b) > 120 {
		return string(b[:120]) + "..."
	}
	return string(b)
}
