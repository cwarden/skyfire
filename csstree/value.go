package csstree

// Value nodes: readSequence (lib/parser/sequence.js), the default and
// value recognizers (lib/syntax/scope/default.js, value.js), var() and
// expression() (lib/syntax/function), and the node parsers of
// lib/syntax/node of CSSTree 3.6.9 (MIT license), over esbuild's tokens.

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// recognizer is a CSSTree scope: getNode, onWhiteSpace and the functions
// with their own argument parsers.
type recognizer struct {
	getNode      func(p *parser, r *recognizer) Node
	onWhiteSpace func(next Node, children []Node) []Node
	functions    map[string]func(p *parser, r *recognizer) []Node
}

var defaultRecognizer = &recognizer{getNode: defaultGetNode}

var valueRecognizer *recognizer

func init() {
	valueRecognizer = &recognizer{
		getNode:      defaultGetNode,
		onWhiteSpace: valueOnWhiteSpace,
		functions: map[string]func(p *parser, r *recognizer) []Node{
			"expression": func(p *parser, _ *recognizer) []Node { return []Node{p.raw(nil, false)} },
			"var":        varFunction,
		},
	}
}

// readSequence reads nodes with the recognizer until it gives none.
func (p *parser) readSequence(r *recognizer, _ any) []Node {
	children := []Node{}
	space := false
	for !p.eof {
		switch p.tokenType {
		case tComment:
			p.next()
			continue
		case tWhiteSpace:
			space = true
			p.next()
			continue
		}
		child := r.getNode(p, r)
		if child == nil {
			break
		}
		if space {
			if r.onWhiteSpace != nil {
				children = r.onWhiteSpace(child, children)
			}
			space = false
		}
		children = append(children, child)
	}
	if space && r.onWhiteSpace != nil {
		children = r.onWhiteSpace(nil, children)
	}
	return children
}

func defaultGetNode(p *parser, r *recognizer) Node {
	switch p.tokenType {
	case tHash:
		return p.hash()
	case tComma:
		return p.operator()
	case tLeftParenthesis:
		return p.parentheses(r)
	case tLeftSquareBracket:
		return p.brackets(r)
	case tString:
		return p.string()
	case tDimension:
		return p.dimension()
	case tPercentage:
		return p.percentage()
	case tNumber:
		return p.number()
	case tFunction:
		if cmpStr(p.src, p.tokenStart, p.tokenEnd, "url(") {
			return p.url()
		}
		return p.function(r)
	case tURL:
		return p.url()
	case tIdent:
		if p.cmpChar(p.tokenStart, 'u') && p.charCodeAt(p.tokenStart+1) == '+' {
			return p.unicodeRange()
		}
		return p.identifier()
	case tDelim:
		switch p.src[p.tokenStart] {
		case '/', '*', '+', '-':
			return p.operator()
		case '#':
			p.error("Hex or identifier is expected", p.tokenStart+1)
		}
	}
	return nil
}

func isPlusMinusOperator(n Node) bool {
	op, ok := n.(*Operator)
	if !ok || op == nil || op.Value == "" {
		return false
	}
	last := op.Value[len(op.Value)-1]
	return last == '-' || last == '+'
}

func valueOnWhiteSpace(next Node, children []Node) []Node {
	if next != nil && isPlusMinusOperator(next) {
		next.(*Operator).Value = " " + next.(*Operator).Value
	}
	if len(children) > 0 && isPlusMinusOperator(children[len(children)-1]) {
		children[len(children)-1].(*Operator).Value += " "
	}
	return children
}

// varFunction parses the arguments of var(): an identifier and, after a
// comma, the fallback as Raw.
func varFunction(p *parser, _ *recognizer) []Node {
	children := []Node{}
	p.skipSC()
	children = append(children, p.identifier())
	p.skipSC()
	if p.tokenType == tComma {
		children = append(children, p.operator())
		children = append(children, p.raw(consumeUntilExclamationMarkOrSemicolon, false))
	}
	return children
}

func (p *parser) value() *Value {
	start := p.tokenStart
	children := p.readSequence(valueRecognizer, nil)
	return &Value{Base: Base{Loc: p.location(start, p.tokenStart)}, Children: children}
}

func (p *parser) identifier() *Identifier {
	start, end := p.tokenStart, p.tokenEnd
	name := p.consume(tIdent)
	return &Identifier{Base: Base{Loc: p.location(start, end)}, Name: name}
}

func (p *parser) operator() *Operator {
	start := p.tokenStart
	p.next()
	return &Operator{Base: Base{Loc: p.location(start, p.tokenStart)}, Value: p.substrToCursor(start)}
}

func (p *parser) hash() *Hash {
	start := p.tokenStart
	p.eat(tHash)
	return &Hash{Base: Base{Loc: p.location(start, p.tokenStart)}, Value: p.substrToCursor(start + 1)}
}

func (p *parser) number() *Number {
	start, end := p.tokenStart, p.tokenEnd
	value := p.consume(tNumber)
	return &Number{Base: Base{Loc: p.location(start, end)}, Value: value}
}

func (p *parser) percentage() *Percentage {
	start, end := p.tokenStart, p.tokenEnd
	value := p.src[start : end-1]
	p.eat(tPercentage)
	return &Percentage{Base: Base{Loc: p.location(start, end)}, Value: value}
}

func (p *parser) dimension() *Dimension {
	start := p.tokenStart
	unitOffset := p.toks[p.tokenIndex].unitOffset
	value := p.src[start : start+unitOffset]
	p.eat(tDimension)
	return &Dimension{Base: Base{Loc: p.location(start, p.tokenStart)}, Value: value, Unit: p.substring(start+len(value), p.tokenStart)}
}

func (p *parser) string() *String {
	start, end := p.tokenStart, p.tokenEnd
	text := p.consume(tString)
	return &String{Base: Base{Loc: p.location(start, end)}, Value: decodeString(text)}
}

func (p *parser) url() *Url {
	start := p.tokenStart
	var value string
	switch p.tokenType {
	case tURL:
		value = decodeURL(p.consume(tURL))
	case tFunction:
		if !cmpStr(p.src, p.tokenStart, p.tokenEnd, "url(") {
			p.error("Function name must be `url`", -1)
		}
		p.eat(tFunction)
		p.skipSC()
		value = decodeString(p.consume(tString))
		p.skipSC()
		if !p.eof {
			p.eat(tRightParenthesis)
		}
	default:
		p.error("Url or Function is expected", -1)
	}
	return &Url{Base: Base{Loc: p.location(start, p.tokenStart)}, Value: value}
}

func (p *parser) function(r *recognizer) *Function {
	start := p.tokenStart
	name := p.consumeFunctionName()
	var children []Node
	if f, ok := r.functions[strings.ToLower(name)]; ok {
		children = f(p, r)
	} else {
		children = p.readSequence(r, nil)
	}
	if !p.eof {
		p.eat(tRightParenthesis)
	}
	return &Function{Base: Base{Loc: p.location(start, p.tokenStart)}, Name: name, Children: children}
}

func (p *parser) parentheses(r *recognizer) *Parentheses {
	start := p.tokenStart
	p.eat(tLeftParenthesis)
	children := p.readSequence(r, nil)
	if !p.eof {
		p.eat(tRightParenthesis)
	}
	return &Parentheses{Base: Base{Loc: p.location(start, p.tokenStart)}, Children: children}
}

func (p *parser) brackets(r *recognizer) *Brackets {
	start := p.tokenStart
	p.eat(tLeftSquareBracket)
	children := p.readSequence(r, nil)
	if !p.eof {
		p.eat(tRightSquareBracket)
	}
	return &Brackets{Base: Base{Loc: p.location(start, p.tokenStart)}, Children: children}
}

// UnicodeRange (lib/syntax/node/UnicodeRange.js). esbuild's lexer splits
// "U+0025-00FF" into the same tokens as CSSTree's tokenizer.

func (p *parser) unicodeRange() *UnicodeRange {
	start := p.tokenStart
	p.eatIdent("u")
	p.scanUnicodeRange()
	return &UnicodeRange{Base: Base{Loc: p.location(start, p.tokenStart)}, Value: p.substrToCursor(start)}
}

func isHexDigit(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func (p *parser) eatHexSequence(offset int, allowDash bool) int {
	length := 0
	for pos := p.tokenStart + offset; pos < p.tokenEnd; pos++ {
		code := p.charCodeAt(pos)
		if code == '-' && allowDash && length != 0 {
			p.eatHexSequence(offset+length+1, false)
			return -1
		}
		if !isHexDigit(code) {
			var msg string
			switch {
			case allowDash && length != 0:
				msg = "Hyphen minus"
				if length < 6 {
					msg += " or hex digit"
				}
				msg += " is expected"
			case length < 6:
				msg = "Hex digit is expected"
			default:
				msg = "Unexpected input"
			}
			p.error(msg, pos)
		}
		length++
		if length > 6 {
			p.error("Too many hex digits", pos)
		}
	}
	p.next()
	return length
}

func (p *parser) eatQuestionMarkSequence(max int) {
	count := 0
	for p.isDelim('?') {
		count++
		if count > max {
			p.error("Too many question marks", -1)
		}
		p.next()
	}
}

func (p *parser) startsWith(code byte) {
	if p.charCodeAt(p.tokenStart) != code {
		if code == '+' {
			p.error("Plus sign is expected", -1)
		}
		p.error("Hyphen minus is expected", -1)
	}
}

func (p *parser) scanUnicodeRange() {
	switch p.tokenType {
	case tNumber:
		hexLength := p.eatHexSequence(1, true)
		if p.isDelim('?') {
			p.eatQuestionMarkSequence(6 - hexLength)
			break
		}
		if p.tokenType == tDimension || p.tokenType == tNumber {
			p.startsWith('-')
			p.eatHexSequence(1, false)
		}
	case tDimension:
		hexLength := p.eatHexSequence(1, true)
		if hexLength > 0 {
			p.eatQuestionMarkSequence(6 - hexLength)
		}
	default:
		p.eatDelim('+')
		if p.tokenType == tIdent {
			hexLength := p.eatHexSequence(0, true)
			if hexLength > 0 {
				p.eatQuestionMarkSequence(6 - hexLength)
			}
			break
		}
		if p.isDelim('?') {
			p.next()
			p.eatQuestionMarkSequence(5)
			break
		}
		p.error("Hex digit or question mark is expected", -1)
	}
}

// Decoding of strings and urls (lib/utils/string.js and url.js of CSSTree).

func isNewline(c byte) bool { return c == '\n' || c == '\r' || c == '\f' }

// consumeEscaped returns the end of the escape at offset (the backslash).
func consumeEscaped(s string, offset int) int {
	if offset+1 >= len(s) {
		return offset + 1
	}
	if !isHexDigit(s[offset+1]) {
		_, size := utf8.DecodeRuneInString(s[offset+1:])
		return offset + 1 + size
	}
	offset += 2
	max := offset + 5
	if max > len(s) {
		max = len(s)
	}
	for offset < max && isHexDigit(s[offset]) {
		offset++
	}
	if offset < len(s) && isWhiteSpace(s[offset]) {
		if s[offset] == '\r' && offset+1 < len(s) && s[offset+1] == '\n' {
			offset += 2
		} else {
			offset++
		}
	}
	return offset
}

func decodeEscaped(escaped string) string {
	if !isHexDigit(escaped[0]) {
		return escaped
	}
	hex := strings.TrimRight(escaped, " \t\n\r\f")
	code, err := strconv.ParseInt(hex, 16, 64)
	if err != nil || code == 0 || (code >= 0xD800 && code <= 0xDFFF) || code > 0x10FFFF {
		code = 0xFFFD
	}
	return string(rune(code))
}

func decodeChars(s string, start, end int) string {
	var b strings.Builder
	for i := start; i <= end; i++ {
		c := s[i]
		if c != '\\' {
			b.WriteByte(c)
			continue
		}
		if i == end {
			if i != len(s)-1 {
				return s[i+1:]
			}
			break
		}
		i++
		c = s[i]
		if !isNewline(c) {
			escapeStart := i - 1
			escapeEnd := consumeEscaped(s, escapeStart)
			i = escapeEnd - 1
			b.WriteString(decodeEscaped(s[escapeStart+1 : escapeEnd]))
		} else if c == '\r' && i+1 < len(s) && s[i+1] == '\n' {
			i++
		}
	}
	return b.String()
}

func decodeString(s string) string {
	if s == "" {
		return ""
	}
	start := 0
	if s[0] == '"' || s[0] == '\'' {
		start = 1
	}
	end := len(s) - 1
	if start == 1 && len(s) > 1 && s[len(s)-1] == s[0] {
		end = len(s) - 2
	}
	return decodeChars(s, start, end)
}

func decodeURL(s string) string {
	start := 4
	end := len(s) - 1
	if s[len(s)-1] == ')' {
		end = len(s) - 2
	}
	for start < end && isWhiteSpace(s[start]) {
		start++
	}
	for start < end && isWhiteSpace(s[end]) {
		end--
	}
	return decodeChars(s, start, end)
}
