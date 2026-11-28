package csstree

// The at-rule preludes that are converted: @supports
// (lib/syntax/node/{Condition,SupportsDeclaration,FeatureFunction,
// GeneralEnclosed}.js), @scope (Scope.js), @page (a selector list) and
// @import without media queries (lib/syntax/atrule/import.js), from CSSTree
// 3.6.9 (MIT license).

func (p *parser) condition(kind string) Node {
	children := []Node{}
scan:
	for !p.eof {
		switch p.tokenType {
		case tComment, tWhiteSpace:
			p.next()
			continue
		case tIdent:
			children = append(children, p.identifier())
		case tLeftParenthesis:
			term := p.parseWithFallback(func() Node {
				if kind != "supports" {
					p.error("feature not converted", -1)
				}
				return p.supportsDeclaration()
			}, func() Node { return nil })
			if term == nil {
				term = p.parseWithFallback(func() Node {
					p.eat(tLeftParenthesis)
					res := p.condition(kind)
					p.eat(tRightParenthesis)
					return res
				}, func() Node { return p.generalEnclosed(kind) })
			}
			children = append(children, term)
		case tFunction:
			term := p.parseWithFallback(func() Node { return p.featureFunction(kind) }, func() Node { return nil })
			if term == nil {
				term = p.generalEnclosed(kind)
			}
			children = append(children, term)
		default:
			break scan
		}
	}
	if len(children) == 0 {
		p.error("Condition is expected", -1)
	}
	return &Condition{Base: Base{Loc: p.locationFromList(children)}, Kind: kind, Children: children}
}

func (p *parser) supportsDeclaration() Node {
	start := p.tokenStart
	p.eat(tLeftParenthesis)
	p.skipSC()
	declaration := p.declaration()
	if !p.eof {
		p.eat(tRightParenthesis)
	}
	return &SupportsDeclaration{Base: Base{Loc: p.location(start, p.tokenStart)}, Declaration: declaration}
}

func (p *parser) featureFunction(kind string) Node {
	start := p.tokenStart
	name := p.consumeFunctionName()
	var parse func() Node
	if kind == "supports" && cmpStr(name, 0, len(name), "selector") {
		parse = func() Node { return p.selector() }
	} else {
		p.error("Unknown feature "+name+"()", -1)
	}
	p.skipSC()
	value := p.parseWithFallback(func() Node {
		startValueToken := p.tokenIndex
		v := parse()
		if !p.eof && !p.isBalanceEdge(startValueToken) {
			p.error("", -1)
		}
		return v
	}, func() Node { return p.raw(nil, false) })
	if !p.eof {
		p.eat(tRightParenthesis)
	}
	return &FeatureFunction{Base: Base{Loc: p.location(start, p.tokenStart)}, Kind: kind, Feature: name, Value: value}
}

func (p *parser) generalEnclosed(kind string) Node {
	start := p.tokenStart
	var function *string
	if p.tokenType == tFunction {
		name := p.consumeFunctionName()
		function = &name
	} else {
		p.eat(tLeftParenthesis)
	}
	var children []Node
	startIndex := p.tokenIndex
	n, err := p.try(func() Node {
		startValueToken := p.tokenIndex
		children = p.readSequence(valueRecognizer, nil)
		if !p.eof && !p.isBalanceEdge(startValueToken) {
			p.error("", -1)
		}
		return nil
	})
	_ = n
	if err != nil {
		p.seek(startIndex)
		children = []Node{p.raw(nil, false)}
	}
	if !p.eof {
		p.eat(tRightParenthesis)
	}
	return &GeneralEnclosed{Base: Base{Loc: p.location(start, p.tokenStart)}, Kind: kind, Function: function, Children: children}
}

func (p *parser) scope() Node {
	var root, limit Node
	p.skipSC()
	startOffset := p.tokenStart
	rawSelector := func() Node { return p.raw(nil, true) }
	if p.tokenType == tLeftParenthesis {
		p.next()
		p.skipSC()
		root = p.parseWithFallback(func() Node { return p.selectorList() }, rawSelector)
		p.skipSC()
		p.eat(tRightParenthesis)
	}
	if p.lookupNonWSType(0) == tIdent {
		p.skipSC()
		p.eatIdent("to")
		p.skipSC()
		p.eat(tLeftParenthesis)
		p.skipSC()
		limit = p.parseWithFallback(func() Node { return p.selectorList() }, rawSelector)
		p.skipSC()
		p.eat(tRightParenthesis)
	}
	return &Scope{Base: Base{Loc: p.location(startOffset, p.tokenStart)}, Root: root, Limit: limit}
}

func (p *parser) layer() Node {
	start := p.tokenStart
	name := p.consume(tIdent)
	for p.isDelim('.') {
		p.eat(tDelim)
		name += "." + p.consume(tIdent)
	}
	return &Layer{Base: Base{Loc: p.location(start, p.tokenStart)}, Name: name}
}

// importFunctionArgument parses the argument of layer() or supports() in
// @import, as parseWithFallback of lib/syntax/atrule/import.js does.
func (p *parser) importFunctionArgument(parse func() Node, fallback func() Node) Node {
	if fallback == nil {
		fallback = func() Node { return p.raw(nil, true) }
	}
	return p.parseWithFallback(func() Node {
		n, err := p.try(parse)
		p.skipSC()
		if p.lookupNonWSType(0) != tRightParenthesis {
			p.error("", -1)
		}
		if err != nil {
			panic(err)
		}
		return n
	}, fallback)
}

func (p *parser) importPrelude() []Node {
	children := []Node{}
	switch p.tokenType {
	case tString:
		children = append(children, p.string())
	case tURL, tFunction:
		children = append(children, p.url())
	default:
		p.error("String or url() is expected", -1)
	}
	p.skipSC()
	if p.tokenType == tIdent && cmpStr(p.src, p.tokenStart, p.tokenEnd, "layer") {
		children = append(children, p.identifier())
	} else if p.tokenType == tFunction && cmpStr(p.src, p.tokenStart, p.tokenEnd, "layer(") {
		children = append(children, p.importFunction(func() []Node {
			p.skipSC()
			list := []Node{}
			node := p.importFunctionArgument(func() Node { return p.layer() }, nil)
			if r, ok := node.(*Raw); !ok || r.Value != "" {
				list = append(list, node)
			}
			return list
		}))
	}
	p.skipSC()
	if p.tokenType == tFunction && cmpStr(p.src, p.tokenStart, p.tokenEnd, "supports(") {
		children = append(children, p.importFunction(func() []Node {
			p.skipSC()
			list := []Node{}
			node := p.importFunctionArgument(func() Node { return p.declaration() }, func() Node {
				return p.importFunctionArgument(func() Node { return p.condition("supports") }, nil)
			})
			if r, ok := node.(*Raw); !ok || r.Value != "" {
				list = append(list, node)
			}
			return list
		}))
	}
	if k := p.lookupNonWSType(0); k == tIdent || k == tLeftParenthesis {
		p.error("prelude not converted", -1)
	}
	return children
}

// importFunction parses layer() or supports() of @import with its own
// argument parser, as Function with the recognizer of import.js does.
func (p *parser) importFunction(args func() []Node) Node {
	start := p.tokenStart
	name := p.consumeFunctionName()
	children := args()
	if !p.eof {
		p.eat(tRightParenthesis)
	}
	return &Function{Base: Base{Loc: p.location(start, p.tokenStart)}, Name: name, Children: children}
}
