package js_parser

import (
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/octoberswimmer/skyfire/estree/ast"
	"github.com/octoberswimmer/skyfire/internal/helpers"
	"github.com/octoberswimmer/skyfire/internal/js_ast"
	"github.com/octoberswimmer/skyfire/internal/js_lexer"
)

// jsxName converts the JSX tag or attribute name that starts at pos. It
// reads the name from the token list: an identifier, optionally followed by
// ":" and an identifier, or by "." and identifiers.
func (c *estConv) jsxName(pos int32) (ast.Node, int32) {
	i := c.tokenIndexAt(pos)
	if i >= len(c.p.lexer.Tokens) {
		return nil, pos
	}
	first := c.p.lexer.Tokens[i]
	name := c.jsxIdentifier(first)
	end := first.End
	if i+2 < len(c.p.lexer.Tokens) && c.p.lexer.Tokens[i+1].Kind == js_lexer.TColon && c.p.lexer.Tokens[i+1].Start == first.End {
		second := c.p.lexer.Tokens[i+2]
		n := &ast.JSXNamespacedName{Namespace: name, Name: c.jsxIdentifier(second)}
		c.set(n, first.Start, second.End)
		return n, second.End
	}
	for i+2 < len(c.p.lexer.Tokens) && c.p.lexer.Tokens[i+1].Kind == js_lexer.TDot {
		prop := c.p.lexer.Tokens[i+2]
		n := &ast.JSXMemberExpression{Object: name, Property: c.jsxIdentifier(prop)}
		c.set(n, first.Start, prop.End)
		name = n
		end = prop.End
		i += 2
	}
	return name, end
}

func (c *estConv) jsxIdentifier(t js_lexer.TokenRecord) ast.Node {
	n := &ast.JSXIdentifier{Name: c.text(t.Start, t.End)}
	return c.set(n, t.Start, t.End)
}

func (c *estConv) jsxElementRange(e js_ast.Expr, d *js_ast.EJSXElement) estRange {
	info := c.est.jsx[d]
	if info == nil {
		return c.exprRange(e)
	}
	if info.closeStart >= 0 {
		return estRange{e.Loc.Start, info.closeEnd}
	}
	return estRange{e.Loc.Start, info.openEnd}
}

func (c *estConv) jsxElement(e js_ast.Expr, d *js_ast.EJSXElement, r estRange) ast.Node {
	info := c.est.jsx[d]
	if info == nil {
		return nil
	}
	r = c.jsxElementRange(e, d)
	children := c.jsxChildren(d, info)

	if d.TagOrNil.Data == nil {
		open := c.set(&ast.JSXOpeningFragment{}, e.Loc.Start, info.openEnd)
		closeNode := c.set(&ast.JSXClosingFragment{}, info.closeStart, info.closeEnd)
		n := &ast.JSXFragment{OpeningFragment: open, ClosingFragment: closeNode, Children: children}
		return c.setR(n, r)
	}

	name, _ := c.jsxName(d.TagOrNil.Loc.Start)
	open := &ast.JSXOpeningElement{Name: name, Attributes: []ast.Node{}, SelfClosing: info.closeStart < 0, TypeArguments: info.typeArgs}
	for i, prop := range d.Properties {
		var ar estJSXAttr
		if i < len(info.attrs) {
			ar = info.attrs[i]
		}
		if prop.Kind == js_ast.PropertySpread {
			n := &ast.JSXSpreadAttribute{Argument: c.expr(prop.ValueOrNil)}
			open.Attributes = append(open.Attributes, c.setR(n, ar.r))
			continue
		}
		attrName, _ := c.jsxName(prop.Key.Loc.Start)
		n := &ast.JSXAttribute{Name: attrName}
		if !(prop.Flags.Has(js_ast.PropertyWasShorthand) && isTrueLiteral(prop.ValueOrNil)) {
			n.Value = c.jsxAttrValue(prop.ValueOrNil, ar)
		}
		open.Attributes = append(open.Attributes, c.setR(n, ar.r))
	}
	c.set(open, e.Loc.Start, info.openEnd)

	n := &ast.JSXElement{OpeningElement: open, Children: children}
	if info.closeStart >= 0 {
		// The closing tag name starts after "</"
		nameStart := info.closeStart
		if t, ok := c.tokenAfter(info.closeStart + 1); ok && t.Kind == js_lexer.TSlash {
			if t2, ok := c.tokenAfter(t.End); ok {
				nameStart = t2.Start
			}
		}
		closeName, _ := c.jsxName(nameStart)
		closeNode := &ast.JSXClosingElement{Name: closeName}
		n.ClosingElement = c.set(closeNode, info.closeStart, info.closeEnd)
	}
	return c.setR(n, r)
}

func isTrueLiteral(e js_ast.Expr) bool {
	b, ok := e.Data.(*js_ast.EBoolean)
	return ok && b.Value
}

func (c *estConv) jsxAttrValue(value js_ast.Expr, ar estJSXAttr) ast.Node {
	switch d := value.Data.(type) {
	case *js_ast.EJSXText:
		r := estRange{value.Loc.Start, value.Loc.Start + int32(len(d.Raw))}
		raw := d.Raw
		decoded := raw
		if len(raw) >= 2 {
			decoded = c.jsxTextValue(raw[1:len(raw)-1], false)
		}
		return c.setR(&ast.Literal{Raw: raw, Value: decoded}, r)
	case *js_ast.EJSXElement:
		if ar.valueRange.end == 0 {
			// An element or fragment without braces, as in foo=<a />
			return c.jsxElement(value, d, estRange{})
		}
	case *js_ast.EMissing:
		empty := &ast.JSXEmptyExpression{}
		c.set(empty, ar.valueRange.start+1, ar.valueRange.end-1)
		n := &ast.JSXExpressionContainer{Expression: empty}
		return c.setR(n, ar.valueRange)
	}
	n := &ast.JSXExpressionContainer{Expression: c.expr(value)}
	return c.setR(n, ar.valueRange)
}

func (c *estConv) jsxChildren(d *js_ast.EJSXElement, info *estJSX) []ast.Node {
	out := []ast.Node{}
	for i, child := range d.NullableChildren {
		var container estRange
		if i < len(info.children) {
			container = info.children[i]
		}
		switch cd := child.Data.(type) {
		case nil:
			empty := &ast.JSXEmptyExpression{}
			c.set(empty, container.start+1, container.end-1)
			n := &ast.JSXExpressionContainer{Expression: empty}
			out = append(out, c.setR(n, container))
			continue
		case *js_ast.EJSXText:
			start := child.Loc.Start
			end := start + int32(len(cd.Raw))
			n := &ast.JSXText{Raw: cd.Raw, Value: c.jsxTextValue(cd.Raw, true)}
			out = append(out, c.set(n, start, end))
			continue
		case *js_ast.EJSXElement:
			if container.start < 0 || container.end <= 0 {
				out = append(out, c.jsxElement(child, cd, estRange{}))
				continue
			}
		case *js_ast.ESpread:
			n := &ast.JSXSpreadChild{Expression: c.expr(cd.Value)}
			out = append(out, c.setR(n, container))
			continue
		}
		n := &ast.JSXExpressionContainer{Expression: c.expr(child)}
		out = append(out, c.setR(n, container))
	}
	return out
}

// jsxTextValue decodes the XML entities in JSX text the way the reference
// parser of the selected flavor does. acorn-jsx (espree) reads at most ten
// characters for an entity, converts numeric entities with
// String.fromCharCode (which keeps the low 16 bits) and, in element
// children, changes CRLF to LF. typescript-estree converts numeric entities
// with String.fromCodePoint. Babel reads named entities like acorn-jsx and
// numeric entities like typescript-estree.
func (c *estConv) jsxTextValue(text string, isChild bool) string {
	if c.ts {
		return decodeJSXEntitiesTS(text)
	}
	if c.babel {
		return decodeJSXEntitiesBabel(text, isChild)
	}
	return decodeJSXEntitiesAcorn(text, isChild)
}

// decodeJSXEntitiesBabel follows jsxReadEntity in @babel/parser. A numeric
// entity is "&#" or "&#x" followed by one or more digits of the radix and
// ";", and is converted with String.fromCodePoint; Babel throws a RangeError
// for code points above U+10FFFF, which are left undecoded here. A named
// entity is looked up when ";" is among the ten characters after "&".
// Unpaired surrogates become U+FFFD, since Go strings hold UTF-8.
func decodeJSXEntitiesBabel(text string, normalizeCRLF bool) string {
	if strings.IndexByte(text, '&') < 0 && (!normalizeCRLF || strings.IndexByte(text, '\r') < 0) {
		return text
	}
	var sb strings.Builder
	for i := 0; i < len(text); {
		ch := text[i]
		if ch == '\r' && normalizeCRLF && i+1 < len(text) && text[i+1] == '\n' {
			sb.WriteByte('\n')
			i += 2
			continue
		}
		if ch != '&' {
			sb.WriteByte(ch)
			i++
			continue
		}
		if r, next, ok := babelJSXEntity(text, i+1); ok {
			sb.WriteRune(r)
			i = next
			continue
		}
		sb.WriteByte('&')
		i++
	}
	return sb.String()
}

// babelJSXEntity decodes the entity whose name starts at text[start], just
// after "&". It returns the decoded rune and the offset after the ";".
func babelJSXEntity(text string, start int) (rune, int, bool) {
	pos := start
	if pos < len(text) && text[pos] == '#' {
		value, end, ok := babelNumericEntity(text, pos+1)
		if !ok || value > 0x10FFFF {
			return 0, 0, false
		}
		r := rune(value)
		if r >= 0xD800 && r <= 0xDFFF {
			r = utf8.RuneError
		}
		return r, end, true
	}
	for count := 0; count < 10 && pos < len(text); count++ {
		if text[pos] == ';' {
			if r, ok := js_lexer.JSXEntity(text[start:pos]); ok {
				return r, pos + 1, true
			}
			return 0, 0, false
		}
		pos++
	}
	return 0, 0, false
}

// babelNumericEntity reads the digits of a numeric entity, which start at
// text[pos] after "&#", and the ";" after them. A value above U+10FFFF is
// returned as 0x110000 or more without overflowing.
func babelNumericEntity(text string, pos int) (value uint64, end int, ok bool) {
	radix := uint64(10)
	if pos < len(text) && text[pos] == 'x' {
		radix = 16
		pos++
	}
	digitsStart := pos
	for pos < len(text) {
		d := uint64(36)
		switch ch := text[pos]; {
		case ch >= '0' && ch <= '9':
			d = uint64(ch - '0')
		case ch >= 'a' && ch <= 'z':
			d = uint64(ch-'a') + 10
		case ch >= 'A' && ch <= 'Z':
			d = uint64(ch-'A') + 10
		}
		if d >= radix {
			break
		}
		if value <= 0x10FFFF {
			value = value*radix + d
		}
		pos++
	}
	if pos == digitsStart || pos >= len(text) || text[pos] != ';' {
		return 0, 0, false
	}
	return value, pos + 1, true
}

// babelJSXEntityOutOfRange returns the offset of the first numeric entity
// in JSX text or an attribute string whose code point is above U+10FFFF,
// for which Babel's String.fromCodePoint call throws a RangeError, and the
// text of that entity. It returns -1 when there is none.
func babelJSXEntityOutOfRange(text string) (int, string) {
	for i := 0; i < len(text); i++ {
		if text[i] != '&' {
			continue
		}
		if _, next, ok := babelJSXEntity(text, i+1); ok {
			i = next - 1
			continue
		}
		if i+1 < len(text) && text[i+1] == '#' {
			if value, end, ok := babelNumericEntity(text, i+2); ok && value > 0x10FFFF {
				return i, text[i:end]
			}
		}
	}
	return -1, ""
}

func decodeJSXEntitiesAcorn(text string, normalizeCRLF bool) string {
	if strings.IndexByte(text, '&') < 0 && (!normalizeCRLF || strings.IndexByte(text, '\r') < 0) {
		return text
	}
	var units []uint16
	appendString := func(s string) {
		units = append(units, utf16.Encode([]rune(s))...)
	}
	for i := 0; i < len(text); {
		ch := text[i]
		if ch == '\r' && normalizeCRLF && i+1 < len(text) && text[i+1] == '\n' {
			units = append(units, '\n')
			i += 2
			continue
		}
		if ch != '&' {
			j := i + 1
			for j < len(text) && text[j] != '&' && text[j] != '\r' {
				j++
			}
			appendString(text[i:j])
			i = j
			continue
		}
		// Read up to ten characters looking for ";"
		decoded := false
		k := i + 1
		count := 0
		for k < len(text) && count < 10 {
			count++
			if text[k] == ';' {
				str := text[i+1 : k]
				if strings.HasPrefix(str, "#x") {
					if v, err := strconv.ParseUint(str[2:], 16, 64); err == nil && len(str) > 2 {
						units = append(units, uint16(v))
						decoded = true
					}
				} else if strings.HasPrefix(str, "#") {
					if v, err := strconv.ParseUint(str[1:], 10, 64); err == nil && len(str) > 1 {
						units = append(units, uint16(v))
						decoded = true
					}
				} else if r, ok := js_lexer.JSXEntity(str); ok {
					units = append(units, utf16.Encode([]rune{r})...)
					decoded = true
				}
				break
			}
			k++
		}
		if decoded {
			i = k + 1
		} else {
			units = append(units, '&')
			i++
		}
	}
	return helpers.UTF16ToString(units)
}

func decodeJSXEntitiesTS(text string) string {
	if strings.IndexByte(text, '&') < 0 {
		return text
	}
	var sb strings.Builder
	for i := 0; i < len(text); {
		if text[i] != '&' {
			sb.WriteByte(text[i])
			i++
			continue
		}
		end := strings.IndexByte(text[i:], ';')
		if end < 2 {
			sb.WriteByte('&')
			i++
			continue
		}
		item := text[i+1 : i+end]
		replaced := false
		if item[0] == '#' {
			var v uint64
			var err error = strconv.ErrSyntax
			if len(item) > 2 && item[1] == 'x' {
				v, err = strconv.ParseUint(item[2:], 16, 64)
			} else if len(item) > 1 {
				v, err = strconv.ParseUint(item[1:], 10, 64)
			}
			if err == nil && v <= 0x10FFFF {
				sb.WriteRune(rune(v))
				replaced = true
			}
		} else if isAlnum(item) {
			if r, ok := js_lexer.JSXEntity(item); ok {
				sb.WriteRune(r)
				replaced = true
			}
		}
		if replaced {
			i += end + 1
		} else {
			sb.WriteByte('&')
			i++
		}
	}
	return sb.String()
}

func isAlnum(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return len(s) > 0
}
