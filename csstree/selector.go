package csstree

// Selectors. esbuild's selector parser decides the structure of selector
// lists (complex and compound selectors, combinators, type, class and ID
// selectors); attribute and pseudo-class selectors are read with the node
// parsers of CSSTree 3.6.9 (lib/syntax/node/{AttributeSelector,
// PseudoClassSelector,PseudoElementSelector,Nth,AnPlusB}.js and
// lib/syntax/pseudo, MIT license), whose selector arguments esbuild's
// selector parser reads again.

import (
	"sort"
	"strings"

	"github.com/octoberswimmer/skyfire/internal/css_ast"
	"github.com/octoberswimmer/skyfire/internal/css_parser"
	"github.com/octoberswimmer/skyfire/internal/logger"
)

// selectorEnd returns the index of the token at which a selector list that
// starts at the current token ends: the first token at the current nesting
// level that is "{", "}", ";", ")", "]" or the end, or a "," when
// stopAtComma is set.
func (p *parser) selectorEnd(stopAtComma bool) int {
	i := p.tokenIndex
	for i < len(p.toks) {
		t := p.toks[i]
		if p.balance[i] < p.tokenIndex {
			return i
		}
		switch t.kind {
		case tLeftCurlyBracket, tRightCurlyBracket, tSemicolon, tRightParenthesis, tRightSquareBracket:
			return i
		case tComma:
			if stopAtComma {
				return i
			}
		}
		if isBlockOpener(t.kind) {
			i = p.balance[i]
			if i >= len(p.toks) {
				return len(p.toks)
			}
		}
		i++
	}
	return len(p.toks)
}

func (p *parser) tokenAt(offset int) int {
	return sort.Search(len(p.toks), func(i int) bool { return p.toks[i].start >= offset })
}

// esbuildSelectors parses the tokens from the current one to end with
// esbuild's selector parser.
func (p *parser) esbuildSelectors(end int, onlyOne bool) ([]css_ast.ComplexSelector, bool) {
	startByte := p.tokenStart
	endByte := len(p.src)
	if end < len(p.toks) {
		endByte = p.toks[end].start
	}
	tokens := p.esTokensIn(startByte, endByte)
	if len(tokens) == 0 {
		return nil, false
	}
	result, ok := css_parser.ParseSelectorsForCSSTree(logger.Source{Contents: p.src}, tokens, css_parser.CSSTreeSelectorOptions{OnlyOneComplexSelector: onlyOne})
	return result.Selectors, ok
}

func (p *parser) selectorList() *SelectorList {
	end := p.selectorEnd(false)
	list, ok := p.esbuildSelectors(end, false)
	if !ok {
		if l := p.keyframeSelectorList(end); l != nil {
			return l
		}
		p.error("Selector is expected", -1)
	}
	children := make([]Node, 0, len(list))
	for _, sel := range list {
		children = append(children, p.convertSelector(sel))
	}
	p.seek(end)
	return &SelectorList{Base: Base{Loc: p.locationFromList(children)}, Children: children}
}

func (p *parser) selector() *Selector {
	end := p.selectorEnd(true)
	list, ok := p.esbuildSelectors(end, true)
	if !ok || len(list) != 1 {
		p.error("Selector is expected", -1)
	}
	sel := p.convertSelector(list[0])
	p.seek(end)
	return sel
}

// keyframeSelectorList reads selectors that are identifiers and
// percentages separated by commas, such as the selectors of the rules of
// "@keyframes", which esbuild's selector parser does not accept and which
// CSSTree reads as type selectors and percentages.
func (p *parser) keyframeSelectorList(end int) *SelectorList {
	var children []Node
	expectSelector := true
	for i := p.tokenIndex; i < end; i++ {
		t := p.toks[i]
		switch t.kind {
		case tWhiteSpace, tComment:
			continue
		case tComma:
			if expectSelector {
				return nil
			}
			expectSelector = true
			continue
		case tIdent, tPercentage:
			if !expectSelector {
				return nil
			}
			expectSelector = false
			var n Node
			loc := p.location(t.start, t.end)
			if t.kind == tIdent {
				n = &TypeSelector{Base: Base{Loc: loc}, Name: p.src[t.start:t.end]}
			} else {
				n = &Percentage{Base: Base{Loc: loc}, Value: p.src[t.start : t.end-1]}
			}
			children = append(children, &Selector{Base: Base{Loc: loc}, Children: []Node{n}})
			continue
		}
		return nil
	}
	if expectSelector {
		return nil
	}
	p.seek(end)
	return &SelectorList{Base: Base{Loc: p.locationFromList(children)}, Children: children}
}

type selectorPart struct {
	start int
	node  func() Node
}

func (p *parser) convertSelector(sel css_ast.ComplexSelector) *Selector {
	var children []Node
	for i, compound := range sel.Selectors {
		if compound.Combinator.Byte != 0 {
			start := int(compound.Combinator.Loc.Start)
			end := start + 1
			if compound.Combinator.Byte == '/' {
				// "/deep/"
				end = start + 1 + strings.IndexByte(p.src[start+1:], '/') + 1
			}
			children = append(children, &Combinator{Base: Base{Loc: p.location(start, end)}, Name: p.src[start:end]})
		} else if i > 0 {
			children = append(children, &Combinator{Name: " "})
		}
		var parts []selectorPart
		if ts := compound.TypeSelector; ts != nil {
			r := ts.Range()
			start, end := int(r.Loc.Start), int(r.End())
			parts = append(parts, selectorPart{start, func() Node {
				return &TypeSelector{Base: Base{Loc: p.location(start, end)}, Name: p.src[start:end]}
			}})
		}
		for _, loc := range compound.NestingSelectorLocs {
			start := int(loc.Start)
			parts = append(parts, selectorPart{start, func() Node {
				return &NestingSelector{Base: Base{Loc: p.location(start, start+1)}}
			}})
		}
		for _, ss := range compound.SubclassSelectors {
			start, end := int(ss.Range.Loc.Start), int(ss.Range.End())
			switch ss.Data.(type) {
			case *css_ast.SSClass:
				parts = append(parts, selectorPart{start, func() Node {
					return &ClassSelector{Base: Base{Loc: p.location(start, end)}, Name: p.src[start+1 : end]}
				}})
			case *css_ast.SSHash:
				parts = append(parts, selectorPart{start, func() Node {
					return &IdSelector{Base: Base{Loc: p.location(start, end)}, Name: p.src[start+1 : end]}
				}})
			case *css_ast.SSAttribute:
				parts = append(parts, selectorPart{start, func() Node {
					p.seek(p.tokenAt(start))
					return p.attributeSelector()
				}})
			default:
				parts = append(parts, selectorPart{start, func() Node {
					p.seek(p.tokenAt(start))
					if p.lookupType(1) == tColon {
						return p.pseudoElementSelector()
					}
					return p.pseudoClassSelector()
				}})
			}
		}
		sort.SliceStable(parts, func(a, b int) bool { return parts[a].start < parts[b].start })
		for _, part := range parts {
			children = append(children, part.node())
		}
	}
	return &Selector{Base: Base{Loc: p.locationFromList(children)}, Children: children}
}

// AttributeSelector

func (p *parser) attributeSelector() Node {
	start := p.tokenStart
	var matcher, flags *string
	var value Node
	p.eat(tLeftSquareBracket)
	p.skipSC()
	name := p.attributeName()
	p.skipSC()
	if p.tokenType != tRightSquareBracket {
		if p.tokenType != tIdent {
			m := p.attributeOperator()
			matcher = &m
			p.skipSC()
			if p.tokenType == tString {
				value = p.string()
			} else {
				value = p.identifier()
			}
			p.skipSC()
		}
		if p.tokenType == tIdent {
			f := p.consume(tIdent)
			flags = &f
			p.skipSC()
		}
	}
	p.eat(tRightSquareBracket)
	return &AttributeSelector{Base: Base{Loc: p.location(start, p.tokenStart)}, Name: name, Matcher: matcher, Value: value, Flags: flags}
}

func (p *parser) attributeName() *Identifier {
	if p.eof {
		p.error("Unexpected end of input", -1)
	}
	start := p.tokenStart
	expectIdent := false
	if p.isDelim('*') {
		expectIdent = true
		p.next()
	} else if !p.isDelim('|') {
		p.eat(tIdent)
	}
	if p.isDelim('|') {
		if p.charCodeAt(p.tokenStart+1) != '=' {
			p.next()
			p.eat(tIdent)
		} else if expectIdent {
			p.error("Identifier is expected", p.tokenEnd)
		}
	} else if expectIdent {
		p.error("Vertical line is expected", -1)
	}
	return &Identifier{Base: Base{Loc: p.location(start, p.tokenStart)}, Name: p.substrToCursor(start)}
}

func (p *parser) attributeOperator() string {
	start := p.tokenStart
	code := p.charCodeAt(start)
	if code != '=' && code != '~' && code != '^' && code != '$' && code != '*' && code != '|' {
		p.error("Attribute selector (=, ~=, ^=, $=, *=, |=) is expected", -1)
	}
	p.next()
	if code != '=' {
		if !p.isDelim('=') {
			p.error("Equal sign is expected", -1)
		}
		p.next()
	}
	return p.substrToCursor(start)
}

// PseudoClassSelector and PseudoElementSelector

var pseudoArguments map[string]func(p *parser) []Node

func init() {
	pseudoArguments = map[string]func(p *parser) []Node{
		"dir":              func(p *parser) []Node { return []Node{p.identifier()} },
		"has":              func(p *parser) []Node { return []Node{p.selectorList()} },
		"lang":             func(p *parser) []Node { return p.languageRangeList() },
		"matches":          func(p *parser) []Node { return []Node{p.selectorList()} },
		"is":               func(p *parser) []Node { return []Node{p.selectorList()} },
		"-moz-any":         func(p *parser) []Node { return []Node{p.selectorList()} },
		"-webkit-any":      func(p *parser) []Node { return []Node{p.selectorList()} },
		"where":            func(p *parser) []Node { return []Node{p.selectorList()} },
		"not":              func(p *parser) []Node { return []Node{p.selectorList()} },
		"nth-child":        func(p *parser) []Node { return []Node{p.nth()} },
		"nth-last-child":   func(p *parser) []Node { return []Node{p.nth()} },
		"nth-last-of-type": func(p *parser) []Node { return []Node{p.nth()} },
		"nth-of-type":      func(p *parser) []Node { return []Node{p.nth()} },
		"slotted":          func(p *parser) []Node { return []Node{p.selector()} },
		"host":             func(p *parser) []Node { return []Node{p.selector()} },
		"host-context":     func(p *parser) []Node { return []Node{p.selector()} },
	}
}

func (p *parser) pseudoArguments() (string, []Node) {
	if p.tokenType != tFunction {
		return p.consume(tIdent), nil
	}
	name := p.consumeFunctionName()
	children := []Node{}
	if p.lookupNonWSType(0) == tRightParenthesis {
		// no arguments
	} else if f, ok := pseudoArguments[strings.ToLower(name)]; ok {
		p.skipSC()
		children = f(p)
		p.skipSC()
	} else {
		children = append(children, p.raw(nil, false))
	}
	p.eat(tRightParenthesis)
	return name, children
}

func (p *parser) pseudoClassSelector() Node {
	start := p.tokenStart
	p.eat(tColon)
	name, children := p.pseudoArguments()
	return &PseudoClassSelector{Base: Base{Loc: p.location(start, p.tokenStart)}, Name: name, Children: children}
}

func (p *parser) pseudoElementSelector() Node {
	start := p.tokenStart
	p.eat(tColon)
	p.eat(tColon)
	name, children := p.pseudoArguments()
	return &PseudoElementSelector{Base: Base{Loc: p.location(start, p.tokenStart)}, Name: name, Children: children}
}

func (p *parser) languageRangeList() []Node {
	children := []Node{}
	p.skipSC()
loop:
	for !p.eof {
		switch p.tokenType {
		case tIdent:
			children = append(children, p.identifier())
		case tString:
			children = append(children, p.string())
		case tComma:
			children = append(children, p.operator())
		case tRightParenthesis:
			break loop
		default:
			p.error("Identifier, string or comma is expected", -1)
		}
		p.skipSC()
	}
	return children
}

// Nth and AnPlusB

func (p *parser) nth() Node {
	p.skipSC()
	start := p.tokenStart
	var n Node
	if p.lookupValue(0, "odd") || p.lookupValue(0, "even") {
		n = p.identifier()
	} else {
		n = p.anPlusB()
	}
	end := p.tokenStart
	p.skipSC()
	var selector *SelectorList
	if p.lookupValue(0, "of") {
		p.next()
		selector = p.selectorList()
		end = p.tokenStart
	}
	return &Nth{Base: Base{Loc: p.location(start, end)}, Nth: n, Selector: selector}
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func (p *parser) checkInteger(offset int, disallowSign bool) {
	pos := p.tokenStart + offset
	code := p.charCodeAt(pos)
	if code == '+' || code == '-' {
		if disallowSign {
			p.error("Number sign is not allowed", -1)
		}
		pos++
	}
	for ; pos < p.tokenEnd; pos++ {
		if !isDigit(p.charCodeAt(pos)) {
			p.error("Integer is expected", pos)
		}
	}
}

func (p *parser) expectCharCode(offset int, code byte) {
	if !p.cmpChar(p.tokenStart+offset, code) {
		msg := ""
		switch code {
		case 'n':
			msg = "N is expected"
		case '-':
			msg = "HyphenMinus is expected"
		}
		p.error(msg, p.tokenStart+offset)
	}
}

func (p *parser) consumeB() *string {
	offset := 0
	var sign byte
	k := p.tokenType
	for k == tWhiteSpace || k == tComment {
		offset++
		k = p.lookupType(offset)
	}
	if k != tNumber {
		if p.isDelimAt('+', offset) || p.isDelimAt('-', offset) {
			sign = '-'
			if p.isDelimAt('+', offset) {
				sign = '+'
			}
			for {
				offset++
				k = p.lookupType(offset)
				if k != tWhiteSpace && k != tComment {
					break
				}
			}
			if k != tNumber {
				p.skip(offset)
				p.checkInteger(0, true)
			}
		} else {
			return nil
		}
	}
	if offset > 0 {
		p.skip(offset)
	}
	if sign == 0 {
		c := p.charCodeAt(p.tokenStart)
		if c != '+' && c != '-' {
			p.error("Number sign is expected", -1)
		}
	}
	p.checkInteger(0, sign != 0)
	b := p.consume(tNumber)
	if sign == '-' {
		b = "-" + b
	}
	return &b
}

func (p *parser) anPlusB() Node {
	start := p.tokenStart
	var a, b *string
	str := func(s string) *string { return &s }
	switch {
	case p.tokenType == tNumber:
		p.checkInteger(0, false)
		b = str(p.consume(tNumber))
	case p.tokenType == tIdent && p.cmpChar(p.tokenStart, '-'):
		a = str("-1")
		p.expectCharCode(1, 'n')
		switch p.tokenEnd - p.tokenStart {
		case 2:
			p.next()
			b = p.consumeB()
		case 3:
			p.expectCharCode(2, '-')
			p.next()
			p.skipSC()
			p.checkInteger(0, true)
			b = str("-" + p.consume(tNumber))
		default:
			p.expectCharCode(2, '-')
			p.checkInteger(3, true)
			p.next()
			b = str(p.substrToCursor(start + 2))
		}
	case p.tokenType == tIdent || (p.isDelim('+') && p.lookupType(1) == tIdent):
		sign := 0
		a = str("1")
		if p.isDelim('+') {
			sign = 1
			p.next()
		}
		p.expectCharCode(0, 'n')
		switch p.tokenEnd - p.tokenStart {
		case 1:
			p.next()
			b = p.consumeB()
		case 2:
			p.expectCharCode(1, '-')
			p.next()
			p.skipSC()
			p.checkInteger(0, true)
			b = str("-" + p.consume(tNumber))
		default:
			p.expectCharCode(1, '-')
			p.checkInteger(2, true)
			p.next()
			b = str(p.substrToCursor(start + sign + 1))
		}
	case p.tokenType == tDimension:
		code := p.charCodeAt(p.tokenStart)
		signLen := 0
		if code == '+' || code == '-' {
			signLen = 1
		}
		i := p.tokenStart + signLen
		for ; i < p.tokenEnd; i++ {
			if !isDigit(p.charCodeAt(i)) {
				break
			}
		}
		if i == p.tokenStart+signLen {
			p.error("Integer is expected", p.tokenStart+signLen)
		}
		p.expectCharCode(i-p.tokenStart, 'n')
		a = str(p.substring(start, i))
		if i+1 == p.tokenEnd {
			p.next()
			b = p.consumeB()
		} else {
			p.expectCharCode(i-p.tokenStart+1, '-')
			if i+2 == p.tokenEnd {
				p.next()
				p.skipSC()
				p.checkInteger(0, true)
				b = str("-" + p.consume(tNumber))
			} else {
				p.checkInteger(i-p.tokenStart+2, true)
				p.next()
				b = str(p.substrToCursor(i + 1))
			}
		}
	default:
		p.error("", -1)
	}
	if a != nil && strings.HasPrefix(*a, "+") {
		a = str((*a)[1:])
	}
	if b != nil && strings.HasPrefix(*b, "+") {
		b = str((*b)[1:])
	}
	return &AnPlusB{Base: Base{Loc: p.location(start, p.tokenStart)}, A: a, B: b}
}
