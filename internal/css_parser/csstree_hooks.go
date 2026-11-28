package css_parser

// Hooks for package csstree, which builds the syntax tree of CSSTree (the
// parser of @eslint/css) from esbuild's tokens. These functions are only
// called by package csstree; esbuild's own CSS parse does not use them.

import (
	"github.com/octoberswimmer/skyfire/internal/ast"
	"github.com/octoberswimmer/skyfire/internal/css_ast"
	"github.com/octoberswimmer/skyfire/internal/css_lexer"
	"github.com/octoberswimmer/skyfire/internal/logger"
)

// CSSTreeSelectorOptions configures ParseSelectorsForCSSTree.
type CSSTreeSelectorOptions struct {
	// OnlyOneComplexSelector accepts a single complex selector without
	// commas, as the arguments of ":host()" and "::slotted()".
	OnlyOneComplexSelector bool
}

// CSSTreeSelectors is the result of ParseSelectorsForCSSTree.
type CSSTreeSelectors struct {
	Selectors []css_ast.ComplexSelector
	Symbols   []ast.Symbol
}

// ParseSelectorsForCSSTree parses tokens, a part of the tokens of source
// from css_lexer.Tokenize, as a selector list with esbuild's selector parser.
// It reports false unless the whole list parses and every token is used
// (whitespace at the end is allowed). Leading combinators are accepted, as
// in nested rules.
func ParseSelectorsForCSSTree(source logger.Source, tokens []css_lexer.Token, opts CSSTreeSelectorOptions) (CSSTreeSelectors, bool) {
	p := parser{
		log:         logger.NewDeferLog(logger.DeferLogNoVerboseOrDebug, nil),
		source:      source,
		tracker:     logger.MakeLineColumnTracker(&source),
		tokens:      tokens,
		prevError:   logger.Loc{Start: -1},
		composes:    make(map[ast.Ref]*css_ast.Composes),
		localScope:  make(map[string]ast.LocRef),
		globalScope: make(map[string]ast.LocRef),
		forCSSTree:  true,
	}
	p.eat(css_lexer.TWhitespace)
	list, ok := p.parseSelectorList(parseSelectorOpts{
		onlyOneComplexSelector: opts.OnlyOneComplexSelector,
	})
	p.eat(css_lexer.TWhitespace)
	if !ok || p.index != len(p.tokens) {
		return CSSTreeSelectors{}, false
	}
	return CSSTreeSelectors{Selectors: list, Symbols: p.symbols}, true
}

// cssTreeConsecutiveCombinators accepts combinators that follow each other,
// as in ".a >>> .b", which CSSTree reads as one combinator node each. Each
// combinator but the last gets a compound selector without parts.
func (p *parser) cssTreeConsecutiveCombinators(result *css_ast.ComplexSelector, combinator css_ast.Combinator) css_ast.Combinator {
	for p.forCSSTree && combinator.Byte != 0 {
		next := p.parseCombinator()
		if next.Byte == 0 {
			break
		}
		result.Selectors = append(result.Selectors, css_ast.CompoundSelector{Combinator: combinator})
		combinator = next
		p.eat(css_lexer.TWhitespace)
	}
	return combinator
}
