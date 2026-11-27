// Command compare parses source files with package estree and compares the
// result with reference JSON written by estree/testdata/dump-estree.js.
//
// Usage:
//
//	go run ./estree/internal/compare -ref DIR -root DIR [-jsx] [-v] file...
//
// For each file, the reference is read from DIR/<path relative to root>.json.
// A reference written by dump-estree.js --parser babel is compared with
// FlavorBabel output, with JSX enabled and a leading byte order mark
// removed, as ESLint and code analyzer's Babel options do. -flavor overrides
// the flavor used for Babel references, to measure how another flavor's
// output differs from Babel's.
// The tool prints one line per file that differs, with the first
// differences, and a summary that counts files by result and differences
// by category.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/octoberswimmer/skyfire/estree"
)

type reference struct {
	Parser string          `json:"parser"`
	AST    json.RawMessage `json:"ast"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func main() {
	refDir := flag.String("ref", "", "directory of reference JSON files")
	root := flag.String("root", ".", "directory that file paths are relative to")
	jsx := flag.Bool("jsx", false, "enable JSX for .js files")
	verbose := flag.Bool("v", false, "print every difference")
	maxDiffs := flag.Int("n", 3, "differences to print per file")
	sourceType := flag.String("source-type", "", "source type for references without a Program (parse errors); others use the reference's sourceType")
	babelFlavor := flag.String("flavor", "babel", "flavor to compare Babel references with: babel, estree or tsestree")
	flag.Parse()

	counts := map[string]int{}
	categories := map[string]int{}
	categoryFiles := map[string][]string{}
	for _, file := range flag.Args() {
		rel, err := filepath.Rel(*root, file)
		if err != nil {
			rel = file
		}
		data, err := os.ReadFile(filepath.Join(*refDir, rel+".json"))
		if err != nil {
			counts["no reference"]++
			continue
		}
		var ref reference
		if err := json.Unmarshal(data, &ref); err != nil {
			counts["bad reference"]++
			continue
		}
		source, err := os.ReadFile(file)
		if err != nil {
			counts["unreadable"]++
			continue
		}
		ext := filepath.Ext(file)
		isTS := ext == ".ts" || ext == ".tsx" || ext == ".mts" || ext == ".cts"
		opts := estree.Options{
			TypeScript: isTS,
			JSX:        ext == ".tsx" || ext == ".jsx" || (!isTS && *jsx),
		}
		var head struct {
			SourceType string `json:"sourceType"`
		}
		json.Unmarshal(ref.AST, &head)
		opts.SourceType = *sourceType
		if head.SourceType != "" {
			opts.SourceType = head.SourceType
		}
		switch ref.Parser {
		case "typescript-estree":
			opts.Flavor = estree.FlavorTSESTree
		case "babel":
			opts.JSX = true
			source = []byte(strings.TrimPrefix(string(source), "\uFEFF"))
			switch *babelFlavor {
			case "estree":
				opts.Flavor = estree.FlavorESTree
			case "tsestree":
				opts.Flavor = estree.FlavorTSESTree
			default:
				opts.Flavor = estree.FlavorBabel
			}
		default:
			opts.Flavor = estree.FlavorESTree
		}

		program, perr := estree.Parse(string(source), opts)
		if ref.Error != nil {
			if perr != nil {
				counts["both failed"]++
			} else {
				counts["reference failed"]++
				fmt.Printf("REFERR %s: %s\n", rel, ref.Error.Message)
			}
			continue
		}
		if perr != nil {
			counts["go failed"]++
			fmt.Printf("GOERR %s: %v\n", rel, perr)
			categories["go parse error"]++
			categoryFiles["go parse error"] = append(categoryFiles["go parse error"], rel)
			continue
		}
		got, err := estree.MarshalJSON(program, opts.Flavor)
		if err != nil {
			counts["marshal failed"]++
			fmt.Printf("MARSHAL %s: %v\n", rel, err)
			continue
		}
		var want, have any
		json.Unmarshal(ref.AST, &want)
		json.Unmarshal(got, &have)
		want = stripStartEnd(want)
		var diffs []diff
		compare("", want, have, &diffs)
		if len(diffs) == 0 {
			counts["match"]++
			continue
		}
		counts["differ"]++
		seen := map[string]bool{}
		for _, d := range diffs {
			if !seen[d.category] {
				seen[d.category] = true
				categories[d.category]++
				categoryFiles[d.category] = append(categoryFiles[d.category], rel)
			}
		}
		fmt.Printf("DIFF %s (%d)\n", rel, len(diffs))
		for i, d := range diffs {
			if i >= *maxDiffs && !*verbose {
				break
			}
			fmt.Printf("    %s: want %s got %s\n", d.path, short(d.want), short(d.have))
		}
	}

	fmt.Println("== files")
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("%6d %s\n", counts[k], k)
	}
	fmt.Println("== difference categories (files)")
	cats := make([]string, 0, len(categories))
	for k := range categories {
		cats = append(cats, k)
	}
	sort.Slice(cats, func(i, j int) bool { return categories[cats[i]] > categories[cats[j]] })
	for _, k := range cats {
		files := categoryFiles[k]
		if len(files) > 3 {
			files = files[:3]
		}
		fmt.Printf("%6d %s  e.g. %s\n", categories[k], k, strings.Join(files, ", "))
	}
}

type diff struct {
	path     string
	category string
	want     any
	have     any
}

func stripStartEnd(v any) any {
	switch v := v.(type) {
	case map[string]any:
		// espree also sets start and end offsets, which equal the range
		if _, ok := v["start"].(float64); ok {
			delete(v, "start")
		}
		if _, ok := v["end"].(float64); ok {
			delete(v, "end")
		}
		for k, x := range v {
			v[k] = stripStartEnd(x)
		}
	case []any:
		for i, x := range v {
			v[i] = stripStartEnd(x)
		}
	}
	return v
}

func nodeType(v any) string {
	if m, ok := v.(map[string]any); ok {
		if t, ok := m["type"].(string); ok {
			return t
		}
	}
	return ""
}

func compare(path string, want any, have any, diffs *[]diff) {
	compareIn(path, "", want, have, diffs)
}

func compareIn(path string, parentType string, want any, have any, diffs *[]diff) {
	if len(*diffs) > 200 {
		return
	}
	add := func(prop string) {
		cat := parentType + "." + prop
		if strings.HasPrefix(path, ".tokens") {
			cat = "tokens." + prop
		} else if strings.HasPrefix(path, ".comments") {
			cat = "comments." + prop
		}
		*diffs = append(*diffs, diff{path: path, category: cat, want: want, have: have})
	}
	switch w := want.(type) {
	case map[string]any:
		h, ok := have.(map[string]any)
		if !ok {
			add("(value)")
			return
		}
		typ := nodeType(w)
		if typ == "" {
			typ = parentType
		}
		if nodeType(h) != nodeType(w) {
			*diffs = append(*diffs, diff{path: path + ".type", category: "type " + nodeType(w) + " vs " + nodeType(h), want: nodeType(w), have: nodeType(h)})
			return
		}
		keys := map[string]bool{}
		for k := range w {
			keys[k] = true
		}
		for k := range h {
			keys[k] = true
		}
		sorted := make([]string, 0, len(keys))
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Slice(sorted, func(i, j int) bool {
			// Compare children before ranges so the first difference is the
			// most specific one
			ri := sorted[i] == "range" || sorted[i] == "loc"
			rj := sorted[j] == "range" || sorted[j] == "loc"
			if ri != rj {
				return !ri
			}
			return sorted[i] < sorted[j]
		})
		for _, k := range sorted {
			wv, wok := w[k]
			hv, hok := h[k]
			if !wok {
				*diffs = append(*diffs, diff{path: path + "." + k, category: typ + "." + k + " (extra)", want: nil, have: hv})
				continue
			}
			if !hok {
				*diffs = append(*diffs, diff{path: path + "." + k, category: typ + "." + k + " (missing)", want: wv, have: nil})
				continue
			}
			if k == "range" || k == "loc" {
				if !reflect.DeepEqual(wv, hv) {
					cat := typ + "." + k
					if strings.HasPrefix(path, ".tokens") {
						cat = "tokens." + k
					} else if strings.HasPrefix(path, ".comments") {
						cat = "comments." + k
					}
					*diffs = append(*diffs, diff{path: path + "." + k, category: cat, want: wv, have: hv})
				}
				continue
			}
			compareIn(path+"."+k, typ, wv, hv, diffs)
		}
	case []any:
		h, ok := have.([]any)
		if !ok {
			add("(value)")
			return
		}
		if len(w) != len(h) {
			add("(length)")
			n := len(w)
			if len(h) < n {
				n = len(h)
			}
			for i := 0; i < n; i++ {
				compareIn(fmt.Sprintf("%s[%d]", path, i), parentType, w[i], h[i], diffs)
			}
			return
		}
		for i := range w {
			compareIn(fmt.Sprintf("%s[%d]", path, i), parentType, w[i], h[i], diffs)
		}
	default:
		if !reflect.DeepEqual(want, have) {
			prop := path[strings.LastIndexByte(path, '.')+1:]
			add(prop)
		}
	}
}

func short(v any) string {
	data, _ := json.Marshal(v)
	s := string(data)
	if len(s) > 120 {
		s = s[:120] + "..."
	}
	return s
}
