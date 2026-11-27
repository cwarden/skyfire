# Skyfire

A fast JavaScript/TypeScript parser library for Go, forked from [esbuild](https://github.com/evanw/esbuild).

## Why Skyfire?

Skyfire exposes esbuild's internal JavaScript parser as a public Go API. This enables:

- **AST access**: Full access to the parsed JavaScript/TypeScript AST
- **Speed**: Leverages esbuild's extremely fast parser
- **ES6+ support**: Handles modern JavaScript including modules, decorators, and class fields
- **Error reporting**: Detailed parse errors with line and column numbers

## Use Cases

- Static analysis of JavaScript/TypeScript code
- Extracting metadata from ES6 modules (imports, exports, decorators)
- Building development tools that need to understand JS/TS structure

## Installation

```bash
go get github.com/octoberswimmer/skyfire
```

## Usage

```go
package main

import (
    "fmt"
    "github.com/octoberswimmer/skyfire/parser"
)

func main() {
    source := `
        import { foo } from 'bar';
        export default class MyClass {
            @api myProperty;
        }
    `

    ast, err := parser.Parse(source, parser.Options{})
    if err != nil {
        fmt.Printf("Parse error: %v\n", err)
        return
    }

    // Access imports, exports, classes, decorators, etc.
    for _, imp := range ast.Imports {
        fmt.Printf("Import: %s\n", imp.Path)
    }
}
```

## ESTree

The `estree` package parses JavaScript, JSX and TypeScript into
[ESTree](https://github.com/estree/estree), the AST format that ESLint rules
work on. For JavaScript the tree matches what
[espree](https://github.com/eslint/js/tree/main/packages/espree) produces;
for TypeScript it matches
[`@typescript-eslint/typescript-estree`](https://typescript-eslint.io/packages/typescript-estree).

```go
import (
    "fmt"

    "github.com/octoberswimmer/skyfire/estree"
    "github.com/octoberswimmer/skyfire/estree/ast"
)

program, err := estree.Parse(source, estree.Options{TypeScript: true, JSX: true})
if err != nil {
    // err is an *estree.Error with Line, Column and Offset
}
ast.Walk(program, func(n ast.Node) bool {
    if call, ok := n.(*ast.CallExpression); ok {
        fmt.Println(call.Range, call.Loc.Start.Line, call.Callee.Type())
    }
    return true
}, nil)
```

- Every node has `Range` (offsets in UTF-16 code units, as in JavaScript
  strings), `Loc` (1-based line, 0-based column in UTF-16 code units) and
  `Parent`.
- `Program.Tokens` and `Program.Comments` hold the tokens and comments in the
  form espree and typescript-estree produce them.
- The node types in package `estree/ast` are generated from the
  typescript-eslint AST specification. JavaScript nodes carry the TypeScript
  properties of that specification (for example `Identifier.TypeAnnotation`),
  and TypeScript syntax is present as `TS*` nodes.
- `EachChild` visits children in the order of `@typescript-eslint/visitor-keys`;
  `ast.ESTreeVisitorKeys` and `ast.TSESTreeVisitorKeys` hold the key lists of
  `eslint-visitor-keys` and `@typescript-eslint/visitor-keys`. `Prop(name)`
  returns a property by its ESTree name.
- `Options.Flavor` selects the conventions of espree or typescript-estree.
  By default JavaScript uses espree's and TypeScript uses typescript-estree's.
  The flavors differ in the TypeScript properties written by
  `estree.MarshalJSON`, the end of the Program range, `sourceType`, the
  classification of some tokens and whether a `#!` line is a comment.
- `Options.SourceType` is `"module"` (the default), `"script"` or
  `"commonjs"`. As in espree, a commonjs source is a script in which
  `return` may appear outside functions, and `Program.SourceType` is
  `"commonjs"`. Scripts and commonjs sources reject `import` and `export`
  statements, `import.meta` and top-level `await`, and allow HTML-like
  comments (`<!--`, `-->`), which appear as `Line` comments. Modules reject
  `return` outside functions (except with typescript-estree and Babel
  conventions, which allow it) and HTML-like comments. For TypeScript,
  `Program.SourceType` is `"module"` for `"module"` and `"script"` otherwise,
  whether or not the file has `import` or `export` statements, as
  `@typescript-eslint/parser` reports it; the Babel flavor reports
  `"script"` for `"script"` and `"commonjs"`, as `@babel/parser` does.
- `estree.FlavorBabel` produces the tree that `@babel/eslint-parser` produces
  for JavaScript with the options Salesforce Code Analyzer passes to it (from
  `@salesforce/eslint-config-lwc`, with `@babel/preset-react` added). Set
  `JSX: true` with it, since those options enable JSX in every JavaScript
  file. It differs from espree's conventions in these ways:
  - Classes and class members have a `decorators` property when they have
    decorators, and their range starts at the first decorator.
  - The Program range starts at the first statement, but its `loc.start`
    column is always 0; it ends at the end of the source, or at the last
    token when the last comment comes after that token.
  - `let` and `yield` tokens are `Identifier` tokens; a template token's
    value holds the cooked string instead of the raw text; a BigInt token's
    value has no numeric separators; a JSX attribute string is a `String`
    token.
  - JSX numeric entities are decoded with `String.fromCodePoint`, so code
    points above U+FFFF are kept.
  - `ImportExpression` has an `attributes` property equal to `options`, and
    `JSXOpeningFragment` has no `attributes` or `selfClosing`.
  - The member and call expressions of an unparenthesized decorator such as
    `@a.b()` have no `optional` property in `MarshalJSON` output.
  - A `#!` line is a `Line` comment, as ESLint turns it into one before it
    calls the parser.
  - The parser rejects decorators before `export`, parameter decorators,
    `accessor` fields, `assert` import attributes, `import defer`,
    `import source`, and HTML-like comments, which this Babel configuration
    rejects, and accepts `super` outside methods, which it allows.

The parser is esbuild's lexer and parser run in a mode that records what
ESTree needs. Only esbuild's parse pass runs; the visit pass, which lowers
syntax and folds constants, does not, so the tree reflects the source as
written. In this mode the lexer records every token and comment, the parser
records where each node ends and which expressions are parenthesized, and
TypeScript types and declarations, which the normal parse skips, are parsed
into nodes. The `parser` package is not affected.

`estree/testdata/dump-estree.js` prints the ESTree that espree,
typescript-estree or (with `--parser babel`) `@babel/eslint-parser` produces
for a file, and `go run ./estree/internal/compare` compares that output with
this package's output, file by file. The tests in `estree/estree_test.go`
compare the files in `estree/testdata/samples` with the stored output of
espree and typescript-estree in `estree/testdata/reference`, and the
JavaScript files in `estree/testdata/samples` and
`estree/testdata/babel-samples` with the stored output of
`@babel/eslint-parser` in `estree/testdata/reference-babel`.

## License

MIT License - see [LICENSE.md](LICENSE.md)

## Acknowledgments

This project is a fork of [esbuild](https://github.com/evanw/esbuild) by Evan Wallace.
The core parser code is from esbuild with modifications to expose it as a public API.
