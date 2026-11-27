package estree_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// The files in testdata/reference were written by testdata/dump-estree.js
// with "--jsx" from the files in testdata/samples, with "--source-type
// commonjs" for commonjs.cjs and "--source-type script" for ts-script.ts.
// Regenerate them with:
//
//	ESTREE_NODE_MODULES=/path/to/node_modules node estree/testdata/dump-estree.js \
//		--jsx --out estree/testdata/reference --root estree/testdata/samples estree/testdata/samples/*
//
// followed by the same command with the source type option for those two
// files. The test parses each sample with the reference's sourceType.
func TestParse_matches_reference_parsers_for_samples(t *testing.T) {
	samples, err := filepath.Glob(filepath.Join("testdata", "samples", "*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) == 0 {
		t.Fatal("no samples")
	}
	for _, sample := range samples {
		name := filepath.Base(sample)
		t.Run(name, func(t *testing.T) {
			source, err := os.ReadFile(sample)
			if err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join("testdata", "reference", name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var ref struct {
				Parser string          `json:"parser"`
				AST    json.RawMessage `json:"ast"`
			}
			if err := json.Unmarshal(data, &ref); err != nil {
				t.Fatal(err)
			}
			var head struct {
				SourceType string `json:"sourceType"`
			}
			if err := json.Unmarshal(ref.AST, &head); err != nil {
				t.Fatal(err)
			}
			ext := filepath.Ext(name)
			opts := estree.Options{
				TypeScript: ext == ".ts" || ext == ".tsx",
				JSX:        ext != ".ts",
				SourceType: head.SourceType,
				Flavor:     estree.FlavorESTree,
			}
			if ref.Parser == "typescript-estree" {
				opts.Flavor = estree.FlavorTSESTree
			}
			program, err := estree.Parse(string(source), opts)
			if err != nil {
				t.Fatal(err)
			}
			got, err := estree.MarshalJSON(program, opts.Flavor)
			if err != nil {
				t.Fatal(err)
			}
			var want, have any
			if err := json.Unmarshal(ref.AST, &want); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(got, &have); err != nil {
				t.Fatal(err)
			}
			if path, w, h, ok := firstDifference("", stripOffsets(want), have); !ok {
				t.Errorf("%s: want %s, got %s", path, short(w), short(h))
			}
		})
	}
}

// The files in testdata/reference-babel were written by
// testdata/dump-estree.js with "--parser babel" from the JavaScript files in
// testdata/samples and testdata/babel-samples. ESTREE_NODE_MODULES must be the
// node_modules directory of @salesforce/plugin-code-analyzer. Regenerate
// them with:
//
//	node estree/testdata/dump-estree.js --parser babel --out estree/testdata/reference-babel \
//		--root estree/testdata/samples estree/testdata/samples/*.js estree/testdata/samples/*.jsx
//	node estree/testdata/dump-estree.js --parser babel --out estree/testdata/reference-babel \
//		--root estree/testdata/babel-samples estree/testdata/babel-samples/*
func TestParse_matches_babel_eslint_parser_for_samples(t *testing.T) {
	var samples []string
	for _, pattern := range []string{"samples/*.js", "samples/*.jsx", "babel-samples/*"} {
		matches, err := filepath.Glob(filepath.Join("testdata", pattern))
		if err != nil {
			t.Fatal(err)
		}
		samples = append(samples, matches...)
	}
	if len(samples) == 0 {
		t.Fatal("no samples")
	}
	for _, sample := range samples {
		name := filepath.Base(sample)
		t.Run(name, func(t *testing.T) {
			source, err := os.ReadFile(sample)
			if err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join("testdata", "reference-babel", name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var ref struct {
				AST json.RawMessage `json:"ast"`
			}
			if err := json.Unmarshal(data, &ref); err != nil {
				t.Fatal(err)
			}
			opts := estree.Options{JSX: true, Flavor: estree.FlavorBabel}
			program, err := estree.Parse(string(source), opts)
			if err != nil {
				t.Fatal(err)
			}
			got, err := estree.MarshalJSON(program, opts.Flavor)
			if err != nil {
				t.Fatal(err)
			}
			var want, have any
			if err := json.Unmarshal(ref.AST, &want); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(got, &have); err != nil {
				t.Fatal(err)
			}
			if path, w, h, ok := firstDifference("", stripOffsets(want), have); !ok {
				t.Errorf("%s: want %s, got %s", path, short(w), short(h))
			}
		})
	}
}

func TestParse_babel_flavor_accepts_and_rejects_what_code_analyzers_babel_options_do(t *testing.T) {
	tests := []struct {
		name   string
		source string
		ok     bool
	}{
		{name: "decorators after export", source: "export @dec class A {}", ok: true},
		{name: "decorators after export default", source: "export default @dec class {}", ok: true},
		{name: "decorators before export", source: "@dec export class A {}"},
		{name: "decorators before export default", source: "@dec export default class {}"},
		{name: "parameter decorators", source: "class A { m(@dec x) {} }"},
		{name: "auto accessors", source: "class A { accessor x = 1; }"},
		{name: "import assertions", source: `import x from "./a.json" assert { type: "json" };`},
		{name: "import attributes", source: `import x from "./a.json" with { type: "json" };`, ok: true},
		{name: "deferred import", source: `import defer * as x from "y";`},
		{name: "source phase import", source: `import source x from "y";`},
		{name: "dynamic source phase import", source: `import.source("y");`},
		{name: "HTML comments in a module", source: "<!-- x\nfoo();"},
		{name: "JSX in a .js file", source: "const a = <div>hi</div>;", ok: true},
		{name: "super outside a method", source: "function f() { return super.x; }", ok: true},
		{name: "return outside a function", source: "return;", ok: true},
		{name: "top-level await", source: "await foo();", ok: true},
		{name: "class fields and private names", source: "class A { x = 1; static #y; m() { return #y in this; } }", ok: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := estree.Parse(tt.source, estree.Options{JSX: true, Flavor: estree.FlavorBabel})
			if tt.ok && err != nil {
				t.Errorf("want no error, got %v", err)
			}
			if !tt.ok && err == nil {
				t.Error("want an error")
			}
		})
	}
}

func TestParse_other_flavors_keep_accepting_syntax_that_babel_rejects(t *testing.T) {
	sources := []string{
		"@dec export class A {}",
		"class A { accessor x = 1; }",
		`import x from "./a.json" assert { type: "json" };`,
		`import defer * as x from "y";`,
	}
	for _, source := range sources {
		for _, flavor := range []estree.Flavor{estree.FlavorESTree, estree.FlavorTSESTree} {
			if _, err := estree.Parse(source, estree.Options{Flavor: flavor}); err != nil {
				t.Errorf("%q with flavor %d: %v", source, flavor, err)
			}
		}
	}
}

func TestParse_reports_and_applies_the_source_type(t *testing.T) {
	tests := []struct {
		name       string
		source     string
		opts       estree.Options
		want       string
		wantErrors bool
	}{
		{name: "espree module is the default", source: "x;", want: "module"},
		{name: "espree script", source: "x;", opts: estree.Options{SourceType: "script"}, want: "script"},
		{name: "espree commonjs", source: "x;", opts: estree.Options{SourceType: "commonjs"}, want: "commonjs"},
		{name: "commonjs allows return outside functions", source: "if (x) return;", opts: estree.Options{SourceType: "commonjs"}, want: "commonjs"},
		{name: "script rejects return outside functions", source: "return;", opts: estree.Options{SourceType: "script"}, wantErrors: true},
		{name: "module rejects return outside functions", source: "return;", wantErrors: true},
		{name: "globalReturn allows return outside functions in a module", source: "return;", opts: estree.Options{GlobalReturn: true}, want: "module"},
		{name: "globalReturn allows return outside functions in a script", source: "return;", opts: estree.Options{SourceType: "script", GlobalReturn: true}, want: "script"},
		{name: "Babel allows return outside functions", source: "return;", opts: estree.Options{Flavor: estree.FlavorBabel}, want: "module"},
		{name: "TypeScript allows return outside functions", source: "return;", opts: estree.Options{TypeScript: true}, want: "module"},
		{name: "commonjs rejects import declarations", source: `import x from "y";`, opts: estree.Options{SourceType: "commonjs"}, wantErrors: true},
		{name: "script rejects export declarations", source: "export const a = 1;", opts: estree.Options{SourceType: "script"}, wantErrors: true},
		{name: "commonjs rejects import.meta", source: "import.meta.url;", opts: estree.Options{SourceType: "commonjs"}, wantErrors: true},
		{name: "commonjs rejects top-level await", source: "await x;", opts: estree.Options{SourceType: "commonjs"}, wantErrors: true},
		{name: "commonjs allows dynamic import", source: `import("x");`, opts: estree.Options{SourceType: "commonjs"}, want: "commonjs"},
		{name: "script allows HTML-like comments", source: "<!-- c\nx;", opts: estree.Options{SourceType: "script"}, want: "script"},
		{name: "module rejects HTML-like comments", source: "<!-- c\nx;", wantErrors: true},
		{name: "TypeScript module without import or export", source: "let x: number;", opts: estree.Options{TypeScript: true}, want: "module"},
		{name: "TypeScript script with import", source: `import x from "y";`, opts: estree.Options{TypeScript: true, SourceType: "script"}, want: "script"},
		{name: "TypeScript commonjs is reported as script", source: "return;", opts: estree.Options{TypeScript: true, SourceType: "commonjs"}, want: "script"},
		{name: "TypeScript script allows top-level await", source: "await x;", opts: estree.Options{TypeScript: true, SourceType: "script"}, want: "script"},
		{name: "Babel module", source: "x;", opts: estree.Options{Flavor: estree.FlavorBabel}, want: "module"},
		{name: "Babel commonjs is reported as script", source: "return;", opts: estree.Options{Flavor: estree.FlavorBabel, SourceType: "commonjs"}, want: "script"},
		{name: "unknown source type", source: "x;", opts: estree.Options{SourceType: "esm"}, wantErrors: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			program, err := estree.Parse(tt.source, tt.opts)
			if tt.wantErrors {
				if err == nil {
					t.Fatal("want an error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if program.SourceType != tt.want {
				t.Errorf("want sourceType %q, got %q", tt.want, program.SourceType)
			}
		})
	}
}

func TestParse_accepts_decorators_on_private_members_in_typescript(t *testing.T) {
	program, err := estree.Parse("class A { @dec #x = 1; @dec static #m() {} }", estree.Options{TypeScript: true})
	if err != nil {
		t.Fatal(err)
	}
	props := find(program, "PropertyDefinition")
	methods := find(program, "MethodDefinition")
	if len(props) != 1 || len(methods) != 1 {
		t.Fatalf("want 1 property and 1 method, got %d and %d", len(props), len(methods))
	}
	for _, n := range []ast.Node{props[0], methods[0]} {
		decorators, _ := n.Prop("decorators")
		if list, _ := decorators.([]ast.Node); len(list) != 1 {
			t.Errorf("%s: want 1 decorator, got %v", n.Type(), decorators)
		}
		key, _ := n.Prop("key")
		if k, _ := key.(ast.Node); k == nil || k.Type() != "PrivateIdentifier" {
			t.Errorf("%s: want a PrivateIdentifier key, got %v", n.Type(), key)
		}
	}
}

func TestParse_babel_flavor_rejects_typescript(t *testing.T) {
	if _, err := estree.Parse("let x: number;", estree.Options{TypeScript: true, Flavor: estree.FlavorBabel}); err == nil {
		t.Error("want an error")
	}
}

// stripOffsets removes the start and end offsets that espree adds next to
// range.
func stripOffsets(v any) any {
	switch v := v.(type) {
	case map[string]any:
		for _, key := range []string{"start", "end"} {
			if _, ok := v[key].(float64); ok {
				delete(v, key)
			}
		}
		for k, x := range v {
			v[k] = stripOffsets(x)
		}
	case []any:
		for i, x := range v {
			v[i] = stripOffsets(x)
		}
	}
	return v
}

func firstDifference(path string, want any, have any) (string, any, any, bool) {
	switch w := want.(type) {
	case map[string]any:
		h, ok := have.(map[string]any)
		if !ok {
			return path, want, have, false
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
		sort.Strings(sorted)
		for _, k := range sorted {
			if p, wv, hv, ok := firstDifference(path+"."+k, w[k], h[k]); !ok {
				return p, wv, hv, false
			}
		}
		return "", nil, nil, true
	case []any:
		h, ok := have.([]any)
		if !ok || len(h) != len(w) {
			return path, want, have, false
		}
		for i := range w {
			if p, wv, hv, ok := firstDifference(fmt.Sprintf("%s[%d]", path, i), w[i], h[i]); !ok {
				return p, wv, hv, false
			}
		}
		return "", nil, nil, true
	}
	if !reflect.DeepEqual(want, have) {
		return path, want, have, false
	}
	return "", nil, nil, true
}

func short(v any) string {
	data, _ := json.Marshal(v)
	if len(data) > 200 {
		return string(data[:200]) + "..."
	}
	return string(data)
}

// find returns the nodes of the given type in visitor key order.
func find(root ast.Node, typ string) []ast.Node {
	var out []ast.Node
	ast.Walk(root, func(n ast.Node) bool {
		if n.Type() == typ {
			out = append(out, n)
		}
		return true
	}, nil)
	return out
}

func TestParse_records_ranges_and_locations(t *testing.T) {
	tests := []struct {
		name   string
		source string
		opts   estree.Options
		typ    string
		index  int
		want   ast.Range
		loc    ast.SourceLocation
	}{
		{
			name:   "parenthesized operand starts the binary expression",
			source: "(a) + b;",
			typ:    "BinaryExpression",
			want:   ast.Range{0, 7},
			loc:    ast.SourceLocation{Start: ast.Position{Line: 1, Column: 0}, End: ast.Position{Line: 1, Column: 7}},
		},
		{
			name:   "parenthesized identifier excludes the parentheses",
			source: "(a) + b;",
			typ:    "Identifier",
			want:   ast.Range{1, 2},
			loc:    ast.SourceLocation{Start: ast.Position{Line: 1, Column: 1}, End: ast.Position{Line: 1, Column: 2}},
		},
		{
			name:   "statement includes its semicolon",
			source: "let x = 1;\nfoo()",
			typ:    "VariableDeclaration",
			want:   ast.Range{0, 10},
			loc:    ast.SourceLocation{Start: ast.Position{Line: 1, Column: 0}, End: ast.Position{Line: 1, Column: 10}},
		},
		{
			name:   "offsets count UTF-16 code units",
			source: "const s = \"\U0001F600\"; x;",
			typ:    "ExpressionStatement",
			want:   ast.Range{16, 18},
			loc:    ast.SourceLocation{Start: ast.Position{Line: 1, Column: 16}, End: ast.Position{Line: 1, Column: 18}},
		},
		{
			name:   "lines start after CRLF",
			source: "a;\r\nbb;",
			typ:    "ExpressionStatement",
			index:  1,
			want:   ast.Range{4, 7},
			loc:    ast.SourceLocation{Start: ast.Position{Line: 2, Column: 0}, End: ast.Position{Line: 2, Column: 3}},
		},
		{
			name:   "template element includes the delimiters",
			source: "`a${b}c`",
			typ:    "TemplateElement",
			index:  1,
			want:   ast.Range{5, 8},
			loc:    ast.SourceLocation{Start: ast.Position{Line: 1, Column: 5}, End: ast.Position{Line: 1, Column: 8}},
		},
		{
			name:   "type annotation starts at the colon",
			source: "let x: number;",
			opts:   estree.Options{TypeScript: true},
			typ:    "TSTypeAnnotation",
			want:   ast.Range{5, 13},
			loc:    ast.SourceLocation{Start: ast.Position{Line: 1, Column: 5}, End: ast.Position{Line: 1, Column: 13}},
		},
		{
			name:   "identifier with a type annotation covers the annotation",
			source: "let x: number;",
			opts:   estree.Options{TypeScript: true},
			typ:    "Identifier",
			want:   ast.Range{4, 13},
			loc:    ast.SourceLocation{Start: ast.Position{Line: 1, Column: 4}, End: ast.Position{Line: 1, Column: 13}},
		},
		{
			name:   "union type ends after a parenthesized member",
			source: "type T = A | (() => void);",
			opts:   estree.Options{TypeScript: true},
			typ:    "TSUnionType",
			want:   ast.Range{9, 25},
			loc:    ast.SourceLocation{Start: ast.Position{Line: 1, Column: 9}, End: ast.Position{Line: 1, Column: 25}},
		},
		{
			name:   "JSX element ends at the closing tag",
			source: "x = <a b=\"c\">{d}</a>;",
			opts:   estree.Options{JSX: true},
			typ:    "JSXElement",
			want:   ast.Range{4, 20},
			loc:    ast.SourceLocation{Start: ast.Position{Line: 1, Column: 4}, End: ast.Position{Line: 1, Column: 20}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			program, err := estree.Parse(tt.source, tt.opts)
			if err != nil {
				t.Fatal(err)
			}
			nodes := find(program, tt.typ)
			if len(nodes) <= tt.index {
				t.Fatalf("found %d %s nodes", len(nodes), tt.typ)
			}
			n := nodes[tt.index]
			if n.GetRange() != tt.want {
				t.Errorf("range: want %v, got %v", tt.want, n.GetRange())
			}
			if n.GetLoc() != tt.loc {
				t.Errorf("loc: want %+v, got %+v", tt.loc, n.GetLoc())
			}
		})
	}
}

func TestParse_keeps_typescript_syntax(t *testing.T) {
	tests := []struct {
		name   string
		source string
		types  []string
	}{
		{"interface", "interface I<T> extends J { a?: T; m(): void; [k: string]: any }",
			[]string{"TSInterfaceDeclaration", "TSInterfaceHeritage", "TSPropertySignature", "TSMethodSignature", "TSIndexSignature"}},
		{"type alias", "type T = { readonly [K in keyof U]-?: U[K] };",
			[]string{"TSTypeAliasDeclaration", "TSMappedType", "TSTypeOperator", "TSIndexedAccessType"}},
		{"expressions", "x as T; y satisfies U; z!; <V>w; f<A>(1); g<B>;",
			[]string{"TSAsExpression", "TSSatisfiesExpression", "TSNonNullExpression", "TSTypeAssertion", "TSTypeParameterInstantiation", "TSInstantiationExpression"}},
		{"declarations", "declare const a: number; declare function f(): void; enum E { A } namespace N {} declare module 'm';",
			[]string{"VariableDeclaration", "TSDeclareFunction", "TSEnumDeclaration", "TSEnumMember", "TSModuleDeclaration"}},
		{"class members", "abstract class C implements I { constructor(private x: number) { } abstract m(): void; o(): void; o() {} }",
			[]string{"TSClassImplements", "TSParameterProperty", "TSAbstractMethodDefinition", "TSEmptyBodyFunctionExpression"}},
		{"imports", "import type { A } from 'a'; import B = require('b'); export = B;",
			[]string{"ImportDeclaration", "TSImportEqualsDeclaration", "TSExternalModuleReference", "TSExportAssignment"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			program, err := estree.Parse(tt.source, estree.Options{TypeScript: true})
			if err != nil {
				t.Fatal(err)
			}
			for _, typ := range tt.types {
				if len(find(program, typ)) == 0 {
					t.Errorf("no %s node", typ)
				}
			}
		})
	}
}

func TestParse_produces_tokens_like_espree(t *testing.T) {
	program, err := estree.Parse("let x = a.default ?? /re/g; `t${1}`; #!x", estree.Options{})
	if err == nil {
		t.Fatal("expected an error for a hashbang that is not at the start")
	}
	program, err = estree.Parse("let x = a.default ?? /re/g; `t${1}`;", estree.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, tok := range program.Tokens {
		got = append(got, tok.Type+":"+tok.Value)
	}
	want := []string{
		"Keyword:let", "Identifier:x", "Punctuator:=", "Identifier:a", "Punctuator:.", "Identifier:default",
		"Punctuator:??", "RegularExpression:/re/g", "Punctuator:;", "Template:`t${", "Numeric:1", "Template:}`", "Punctuator:;",
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("want %v\n got %v", want, got)
	}
	regex := program.Tokens[7].Regex
	if regex == nil || regex.Pattern != "re" || regex.Flags != "g" {
		t.Errorf("regex: %+v", regex)
	}
}

func TestParse_splits_greater_than_tokens_in_type_arguments(t *testing.T) {
	program, err := estree.Parse("let x: A<B<C>> = y >> 1;", estree.Options{TypeScript: true})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, tok := range program.Tokens {
		got = append(got, tok.Value)
	}
	want := "let x : A < B < C > > = y >> 1 ;"
	if strings.Join(got, " ") != want {
		t.Errorf("want %q, got %q", want, strings.Join(got, " "))
	}
}

func TestParse_collects_comments(t *testing.T) {
	program, err := estree.Parse("#!/usr/bin/env node\n// line\n/* block */ x;", estree.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range program.Comments {
		got = append(got, fmt.Sprintf("%s:%q@%d", c.Type, c.Value, c.Range[0]))
	}
	want := []string{`Hashbang:"/usr/bin/env node"@0`, `Line:" line"@20`, `Block:" block "@28`}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("want %v, got %v", want, got)
	}

	// typescript-estree does not report the hashbang as a comment
	program, err = estree.Parse("#!/usr/bin/env node\nx;", estree.Options{TypeScript: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(program.Comments) != 0 {
		t.Errorf("want no comments, got %+v", program.Comments)
	}
}

func TestParse_reports_syntax_errors_with_line_and_column(t *testing.T) {
	_, err := estree.Parse("let a = 1;\nlet b = ;", estree.Options{})
	e, ok := err.(*estree.Error)
	if !ok {
		t.Fatalf("want *estree.Error, got %v", err)
	}
	if e.Line != 2 || e.Column != 8 || e.Offset != 19 {
		t.Errorf("want 2:8 at offset 19, got %d:%d at offset %d (%s)", e.Line, e.Column, e.Offset, e.Message)
	}
}

func TestParse_sets_parents_and_walks_in_visitor_key_order(t *testing.T) {
	program, err := estree.Parse("function f(a, b = 1) { return a + b; }", estree.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	ast.Walk(program, func(n ast.Node) bool {
		if n != ast.Node(program) && n.GetParent() == nil {
			t.Errorf("%s has no parent", n.Type())
		}
		order = append(order, n.Type())
		return true
	}, nil)
	want := "Program FunctionDeclaration Identifier Identifier AssignmentPattern Identifier Literal BlockStatement ReturnStatement BinaryExpression Identifier Identifier"
	if strings.Join(order, " ") != want {
		t.Errorf("want %s\n got %s", want, strings.Join(order, " "))
	}
	ret := find(program, "ReturnStatement")[0]
	if ret.GetParent().Type() != "BlockStatement" {
		t.Errorf("parent of ReturnStatement: %s", ret.GetParent().Type())
	}
	if op, ok := find(program, "BinaryExpression")[0].Prop("operator"); !ok || op != "+" {
		t.Errorf("operator: %v", op)
	}
}

func TestParse_uses_typescript_estree_conventions_for_typescript(t *testing.T) {
	program, err := estree.Parse("let x = 1;\n", estree.Options{TypeScript: true})
	if err != nil {
		t.Fatal(err)
	}
	if program.SourceType != "module" {
		t.Errorf("sourceType: want module, got %s", program.SourceType)
	}
	if program.Range != (ast.Range{0, 11}) {
		t.Errorf("program range: want [0,11], got %v", program.Range)
	}
	data, err := estree.MarshalJSON(program, estree.FlavorTSESTree)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"decorators":[]`) {
		t.Errorf("typescript-estree JSON should have decorators: %s", data)
	}
	data, err = estree.MarshalJSON(program, estree.FlavorESTree)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"decorators"`) {
		t.Errorf("espree JSON should not have decorators: %s", data)
	}
}
