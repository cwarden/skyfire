// Package estree parses JavaScript and TypeScript into ESTree, the AST
// format that ESLint rules work on.
//
// For JavaScript the tree follows espree (the parser ESLint uses by
// default); for TypeScript it follows @typescript-eslint/typescript-estree.
// FlavorBabel makes the tree for JavaScript follow @babel/eslint-parser as
// Salesforce Code Analyzer configures it.
// Every node has a range in UTF-16 code units and a line and column
// location, the Program has the token and comment lists, and TypeScript
// syntax is present as TS* nodes.
//
// The parser is esbuild's lexer and parser run in a mode that records the
// information ESTree needs. Only esbuild's parse pass runs, so the tree
// matches the source: nothing is lowered, folded or removed.
package estree

import (
	"fmt"
	"unicode/utf8"

	"github.com/octoberswimmer/skyfire/estree/ast"
	"github.com/octoberswimmer/skyfire/internal/js_parser"
	"github.com/octoberswimmer/skyfire/internal/logger"
)

// Flavor selects espree or typescript-estree output conventions.
type Flavor = ast.Flavor

const (
	// FlavorDefault uses espree conventions for JavaScript and
	// typescript-estree conventions for TypeScript.
	FlavorDefault Flavor = 0
	// FlavorESTree uses espree conventions.
	FlavorESTree = ast.FlavorESTree
	// FlavorTSESTree uses typescript-estree conventions.
	FlavorTSESTree = ast.FlavorTSESTree
	// FlavorBabel uses the conventions of @babel/eslint-parser with the
	// options that Salesforce Code Analyzer uses for JavaScript files. It
	// differs from FlavorESTree in decorators, the Program range, token
	// types and values, JSX entity decoding and ImportExpression.attributes,
	// and it rejects the syntax that this Babel configuration rejects. It
	// cannot be combined with TypeScript.
	FlavorBabel = ast.FlavorBabel
)

// Options configures Parse.
type Options struct {
	// TypeScript enables TypeScript syntax.
	TypeScript bool

	// JSX enables JSX syntax.
	JSX bool

	// SourceType is "module" (the default), "script" or "commonjs". A
	// commonjs source is a script in which "return" may appear outside
	// functions. With FlavorESTree, Program.sourceType is this value, as in
	// espree. With FlavorTSESTree it is "module" for "module" and "script"
	// otherwise, whether or not the file has import or export statements,
	// as in @typescript-eslint/parser. With FlavorBabel it is "module" for
	// "module" and "script" otherwise, as in @babel/parser; Code Analyzer
	// parses every JavaScript file, including .cjs files, as a module.
	SourceType string

	// GlobalReturn allows "return" outside functions, as espree's
	// ecmaFeatures.globalReturn option does. It applies to FlavorESTree;
	// FlavorTSESTree and FlavorBabel always allow such a return, as
	// typescript-estree and Code Analyzer's Babel options do.
	GlobalReturn bool

	// Flavor selects the output conventions. The flavors differ in the
	// TypeScript properties of JavaScript nodes, the end of the Program
	// range, the value of JSXText tokens and whether a #! line is a comment.
	// Code Analyzer's Babel options enable JSX in every JavaScript file, so
	// set JSX with FlavorBabel to match it.
	Flavor Flavor
}

// Error is a syntax error.
type Error struct {
	Message string
	// Line is 1-based and Column is 0-based, in bytes.
	Line   int
	Column int
	// Offset is the byte offset of the error in the source.
	Offset int
	// Column16 and Offset16 are Column and Offset in UTF-16 code units, as
	// JavaScript parsers count them. An offset inside the UTF-8 encoding of
	// a character above U+FFFF counts as the second code unit of its
	// surrogate pair, where espree and Babel report some errors.
	Column16 int
	Offset16 int
}

func (e *Error) Error() string {
	return fmt.Sprintf("%d:%d: %s", e.Line, e.Column, e.Message)
}

// Node, Program and the other node types are defined in package ast.
type (
	Node           = ast.Node
	Program        = ast.Program
	Token          = ast.Token
	Comment        = ast.Comment
	Range          = ast.Range
	Position       = ast.Position
	SourceLocation = ast.SourceLocation
)

// Parse parses source and returns its ESTree Program. The parents of all
// nodes are set. When the source has a syntax error, Parse returns an
// *Error for the first error.
func Parse(source string, opts Options) (*Program, error) {
	log := logger.NewDeferLog(logger.DeferLogNoVerboseOrDebug, nil)
	flavor := opts.Flavor
	if flavor == FlavorDefault {
		flavor = FlavorESTree
		if opts.TypeScript {
			flavor = FlavorTSESTree
		}
	}
	if flavor == FlavorBabel && opts.TypeScript {
		return nil, &Error{Message: "FlavorBabel cannot be used with TypeScript"}
	}
	switch opts.SourceType {
	case "", "module", "script", "commonjs":
	default:
		return nil, &Error{Message: fmt.Sprintf("invalid source type %q", opts.SourceType)}
	}
	program, ok := js_parser.ParseESTree(log, logger.Source{Contents: source}, js_parser.ESTreeOptions{
		TypeScript:   opts.TypeScript,
		JSX:          opts.JSX,
		SourceType:   opts.SourceType,
		GlobalReturn: opts.GlobalReturn,
		Flavor:       flavor,
	})
	for _, msg := range log.Done() {
		if msg.Kind != logger.Error {
			continue
		}
		e := &Error{Message: msg.Data.Text}
		if loc := msg.Data.Location; loc != nil {
			e.Line = loc.Line
			e.Column = loc.Column
			lineStart := lineOffset(source, loc.Line)
			e.Offset = lineStart + loc.Column
			e.Offset16 = utf16Offset(source, e.Offset)
			e.Column16 = e.Offset16 - utf16Offset(source, lineStart)
		}
		return nil, e
	}
	if !ok || program == nil {
		return nil, &Error{Message: "parse failed"}
	}
	return program, nil
}

// utf16Offset returns the number of UTF-16 code units before the byte
// offset. An offset inside a character above U+FFFF counts its first code
// unit.
func utf16Offset(source string, offset int) int {
	units := 0
	for i := 0; i < offset && i < len(source); {
		r, size := utf8.DecodeRuneInString(source[i:])
		if r >= 0x10000 {
			if offset < i+size {
				return units + 1
			}
			units += 2
		} else {
			units++
		}
		i += size
	}
	return units
}

func lineOffset(source string, line int) int {
	offset := 0
	for l := 1; l < line && offset < len(source); offset++ {
		if source[offset] == '\n' {
			l++
		}
	}
	return offset
}

// MarshalJSON writes node as JSON in the shape that espree or
// typescript-estree produces. See ast.MarshalJSON.
func MarshalJSON(node Node, flavor Flavor) ([]byte, error) {
	return ast.MarshalJSON(node, flavor)
}
