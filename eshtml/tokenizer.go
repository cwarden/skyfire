// This file is ported from es-html-parser 1.0.0-alpha.8
// (https://github.com/yeonjuan/es-html-parser), src/tokenizer/tokenize.ts,
// src/tokenizer/handlers/*.ts, src/utils/calculate-token-*.ts,
// parse-open-tag-name.ts, parse-close-tag-name.ts and is-whitespace.ts.
//
// MIT License
//
// Copyright (c) 2022 YeonJuan
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in all
// copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
// SOFTWARE.

package eshtml

import (
	"strings"
	"unicode"
	"unicode/utf16"
)

type tokenizerContext int

const (
	ctxData tokenizerContext = iota
	ctxOpenTagStart
	ctxCloseTag
	ctxAttributes
	ctxOpenTagEnd
	ctxAttributeKey
	ctxAttributeValue
	ctxAttributeValueBare
	ctxAttributeValueWrapped
	ctxScriptContent
	ctxStyleContent
	ctxDoctypeOpen
	ctxDoctypeClose
	ctxDoctypeAttributes
	ctxDoctypeAttributeWrapped
	ctxDoctypeAttributeBare
	ctxCommentContent
	// ctxNone is the context that es-html-parser looks up for the tag names
	// "constructor" and "__proto__", which name Object.prototype
	// properties; it has no handler.
	ctxNone
)

// Token types whose value names an Object.prototype property: the type of
// the start and end tokens of elements named "constructor" (a function,
// which JSON.stringify leaves out) and "__proto__" (an object, written as
// {}).
const (
	typeFunction = "\x00function"
	typeObject   = "\x00object"
)

// optionalString is a JavaScript string or undefined.
type optionalString struct {
	value string
	set   bool
}

type tokenizer struct {
	sc       *sourceCode
	context  tokenizerContext
	decision charsBuffer
	acc      charsBuffer
	tokens   []*Token

	attributesTagName optionalString
	openTagEndTagName optionalString
	wrapper           []uint16
	doctypeWrapper    []uint16
}

// Error is an exception that es-html-parser throws, with its message.
type Error struct {
	Message string
}

func (e *Error) Error() string { return e.Message }

// throw is how the port raises es-html-parser's exceptions; parse recovers
// them.
type throw struct{ err *Error }

func raise(message string) {
	panic(throw{&Error{Message: message}})
}

func tokenize(text []uint16) *tokenizer {
	t := &tokenizer{sc: newSourceCode(text), context: ctxData}
	for !t.sc.isEOF() {
		t.decision.concat(t.sc.current())
		t.parse()
	}
	t.sc.prev()
	switch t.context {
	case ctxData:
		t.dataContentEnd()
	case ctxNone:
		raise("Cannot read properties of undefined (reading 'handleContentEnd')")
	}
	return t
}

func (t *tokenizer) parse() {
	switch t.context {
	case ctxData:
		t.data()
	case ctxOpenTagStart:
		t.openTagStart()
	case ctxCloseTag:
		t.closeTag()
	case ctxAttributes:
		t.attributes()
	case ctxOpenTagEnd:
		t.openTagEnd()
	case ctxAttributeKey:
		t.attributeKey()
	case ctxAttributeValue:
		t.attributeValue()
	case ctxAttributeValueBare:
		t.attributeValueBare()
	case ctxAttributeValueWrapped:
		t.attributeValueWrapped()
	case ctxScriptContent:
		t.tagContent(isClosingScriptTag, "ScriptTagContent", "CloseScriptTag")
	case ctxStyleContent:
		t.tagContent(isClosingStyleTag, "StyleTagContent", "CloseStyleTag")
	case ctxDoctypeOpen:
		t.doctypeOpen()
	case ctxDoctypeClose:
		t.doctypeClose()
	case ctxDoctypeAttributes:
		t.doctypeAttributes()
	case ctxDoctypeAttributeWrapped:
		t.doctypeAttributeWrapped()
	case ctxDoctypeAttributeBare:
		t.doctypeAttributeBare()
	case ctxCommentContent:
		t.commentContent()
	default:
		raise("Cannot read properties of undefined (reading 'parse')")
	}
}

func (t *tokenizer) push(tok *Token) { t.tokens = append(t.tokens, tok) }

func (t *tokenizer) str(v []uint16) string { return string(utf16.Decode(v)) }

// position is calculateTokenPosition.
func (t *tokenizer) position(keepBuffer bool) (Range, SourceLocation) {
	index := t.sc.position()
	start := index - (t.acc.length() - 1) - t.decision.length()
	end := index
	if !keepBuffer {
		end = index - t.decision.length()
	}
	r := Range{start, end + 1}
	return r, t.sc.locationOf(r)
}

func (t *tokenizer) token(typ string, value string, keepBuffer bool, templates bool) {
	r, loc := t.position(keepBuffer)
	t.push(&Token{Type: typ, Value: value, Range: r, Loc: loc, HasTemplates: templates})
}

func (t *tokenizer) tokenAt(typ string, value string, r Range) {
	t.push(&Token{Type: typ, Value: value, Range: r, Loc: t.sc.locationOf(r)})
}

func (t *tokenizer) clearBoth() {
	t.acc.clear()
	t.decision.clear()
}

// accumulate is the default branch of most handlers.
func (t *tokenizer) accumulate() {
	t.acc.concatBuffer(&t.decision)
	t.decision.clear()
	t.sc.next()
}

func isWhitespace(v []uint16) bool {
	return len(v) == 1 && (v[0] == ' ' || v[0] == '\n' || v[0] == '\t' || v[0] == '\r')
}

func isWordChar(c uint16) bool {
	return c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// isJSWhitespace is JavaScript's \s: WhiteSpace and LineTerminator.
func isJSWhitespace(c uint16) bool {
	switch c {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return c >= 0x2000 && c <= 0x200a
}

func asciiLower(c uint16) uint16 {
	if c >= 'A' && c <= 'Z' {
		return c + 32
	}
	return c
}

// containsClosingTag reports whether v contains "</" name \s* ">", as the
// regular expression /<\/name\s*>/i tests it.
func containsClosingTag(v []uint16, name string) bool {
	for i := 0; i+2+len(name) < len(v)+1; i++ {
		if v[i] != '<' || v[i+1] != '/' {
			continue
		}
		j := i + 2
		ok := true
		for k := 0; k < len(name); k++ {
			if j >= len(v) || asciiLower(v[j]) != uint16(name[k]) {
				ok = false
				break
			}
			j++
		}
		if !ok {
			continue
		}
		for j < len(v) && isJSWhitespace(v[j]) {
			j++
		}
		if j < len(v) && v[j] == '>' {
			return true
		}
	}
	return false
}

func isClosingScriptTag(v []uint16) bool { return containsClosingTag(v, "script") }

func isClosingStyleTag(v []uint16) bool { return containsClosingTag(v, "style") }

// isIncompleteClosingTag is /<\/[^>]+$/.
func isIncompleteClosingTag(v []uint16) bool {
	for i := len(v) - 1; i >= 0; i-- {
		if v[i] == '>' {
			return false
		}
		if i >= 1 && v[i-1] == '<' && v[i] == '/' && i+1 < len(v) {
			return true
		}
	}
	return false
}

// jsToLower is String.prototype.toLowerCase: Unicode's lowercase mapping
// with the special cases that change the length (İ) or depend on the
// context (final Σ).
func jsToLower(s string) string {
	if isASCII(s) {
		return strings.ToLower(s)
	}
	runes := []rune(s)
	var b strings.Builder
	for i, r := range runes {
		switch r {
		case 0x130:
			b.WriteString("i̇")
			continue
		case 0x3a3:
			if i > 0 && unicode.IsLetter(runes[i-1]) && (i+1 == len(runes) || !unicode.IsLetter(runes[i+1])) {
				b.WriteRune(0x3c2)
				continue
			}
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// jsTrim is String.prototype.trim.
func jsTrim(v []uint16) []uint16 {
	for len(v) > 0 && isJSWhitespace(v[0]) {
		v = v[1:]
	}
	for len(v) > 0 && isJSWhitespace(v[len(v)-1]) {
		v = v[:len(v)-1]
	}
	return v
}

// parseOpenTagName matches /^<(\S+)/ and lowercases the name.
func parseOpenTagName(v []uint16) string {
	n := 0
	if len(v) > 0 && v[0] == '<' {
		for n+1 < len(v) && !isJSWhitespace(v[n+1]) {
			n++
		}
	}
	if n == 0 {
		raise("Unable to parse open tag name.\n" + string(utf16.Decode(v)) + " does not match pattern of opening tag.")
	}
	return jsToLower(string(utf16.Decode(v[1 : n+1])))
}

// parseCloseTagName matches /^<\/((?:.|\n)*)>$/, trims the name and
// lowercases it. "." does not match \r, U+2028 and U+2029, so a closing tag
// that contains one of them does not match.
func parseCloseTagName(value string) string {
	v := utf16.Encode([]rune(value))
	ok := len(v) >= 3 && v[0] == '<' && v[1] == '/' && v[len(v)-1] == '>'
	if ok {
		for _, c := range v[2 : len(v)-1] {
			if c == '\r' || c == 0x2028 || c == 0x2029 {
				ok = false
				break
			}
		}
	}
	if !ok {
		raise("Unable to parse close tag name.\n" + value + " does not match pattern of closing tag.")
	}
	return jsToLower(string(utf16.Decode(jsTrim(v[2 : len(v)-1]))))
}

func isPrototypeName(name string) bool {
	return name == "constructor" || name == "__proto__"
}

// startTokenType is tokensMap[tagName] || tokensMap.default of
// open-tag-start.ts; a tag name that names an Object.prototype property
// gives that property.
func startTokenType(name optionalString) string {
	switch {
	case name.set && name.value == "script":
		return "OpenScriptTagStart"
	case name.set && name.value == "style":
		return "OpenStyleTagStart"
	case name.set && name.value == "constructor":
		return typeFunction
	case name.set && name.value == "__proto__":
		return typeObject
	}
	return "OpenTagStart"
}

func endTokenType(name optionalString) string {
	switch {
	case name.set && name.value == "script":
		return "OpenScriptTagEnd"
	case name.set && name.value == "style":
		return "OpenStyleTagEnd"
	case name.set && name.value == "constructor":
		return typeFunction
	case name.set && name.value == "__proto__":
		return typeObject
	}
	return "OpenTagEnd"
}

// data.ts

func (t *tokenizer) data() {
	v := t.decision.value()
	switch {
	case len(v) >= 2 && v[0] == '<' && isWordChar(v[1]):
		t.textBefore()
		t.acc.replace(&t.decision)
		t.decision.clear()
		t.context = ctxOpenTagStart
		t.sc.next()
	case equalsASCII(v, "</"):
		t.textBefore()
		t.acc.replace(&t.decision)
		t.decision.clear()
		t.context = ctxCloseTag
		t.sc.next()
	case equalsASCII(v, "<") || equalsASCII(v, "<!") || equalsASCII(v, "<!-"):
		t.sc.next()
	case equalsASCII(v, "<!--"):
		t.textBefore()
		index := t.sc.position()
		t.tokenAt("CommentOpen", t.str(v), Range{index - 3, index + 1})
		t.clearBoth()
		t.context = ctxCommentContent
		t.sc.next()
	case isIncompleteDoctype(v):
		t.sc.next()
	case isDoctype(v):
		t.textBefore()
		t.acc.replace(&t.decision)
		t.decision.clear()
		t.context = ctxDoctypeOpen
		t.sc.next()
	default:
		t.accumulate()
	}
}

func upperASCII(v []uint16) []uint16 {
	u := make([]uint16, len(v))
	for i, c := range v {
		if c >= 'a' && c <= 'z' {
			c -= 32
		}
		u[i] = c
	}
	return u
}

func isIncompleteDoctype(v []uint16) bool {
	u := upperASCII(v)
	for _, s := range []string{"<!", "<!D", "<!DO", "<!DOC", "<!DOCT", "<!DOCTY", "<!DOCTYP"} {
		if equalsASCII(u, s) {
			return true
		}
	}
	return false
}

func isDoctype(v []uint16) bool { return equalsASCII(upperASCII(v), "<!DOCTYPE") }

// textBefore pushes the text accumulated before a tag, comment or
// doctype (generateTextToken).
func (t *tokenizer) textBefore() {
	if t.acc.length() != 0 {
		t.token("Text", t.acc.str(), false, true)
	}
}

func (t *tokenizer) dataContentEnd() {
	text := append(append([]uint16(nil), t.acc.value()...), t.decision.value()...)
	if len(text) != 0 {
		t.token("Text", t.str(text), false, true)
	}
}

// open-tag-start.ts

func (t *tokenizer) openTagStart() {
	v := t.decision.value()
	switch {
	case equalsASCII(v, ">") || equalsASCII(v, "/"):
		name := optionalString{parseOpenTagName(t.acc.value()), true}
		t.token(startTokenType(name), t.acc.str(), false, false)
		t.decision.clear()
		t.acc.clear()
		t.context = ctxOpenTagEnd
		t.openTagEndTagName = name
	case isWhitespace(v):
		name := optionalString{parseOpenTagName(t.acc.value()), true}
		t.token(startTokenType(name), t.acc.str(), false, false)
		t.clearBoth()
		t.context = ctxAttributes
		t.attributesTagName = name
		t.sc.next()
	default:
		t.accumulate()
	}
}

// close-tag.ts

func (t *tokenizer) closeTag() {
	if equalsASCII(t.decision.value(), ">") {
		t.token("CloseTag", t.acc.str()+t.decision.str(), true, false)
		t.clearBoth()
		t.context = ctxData
		t.sc.next()
		return
	}
	t.accumulate()
}

// attributes.ts

func (t *tokenizer) attributes() {
	v := t.decision.value()
	switch {
	case equalsASCII(v, ">") || equalsASCII(v, "/"):
		name := t.attributesTagName
		t.clearBoth()
		t.context = ctxOpenTagEnd
		t.openTagEndTagName = name
		t.attributesTagName = optionalString{}
	case equalsASCII(v, "="):
		t.token("AttributeAssignment", t.decision.str(), true, false)
		t.clearBoth()
		t.context = ctxAttributeValue
		t.sc.next()
	case !isWhitespace(v):
		t.acc.replace(&t.decision)
		t.context = ctxAttributeKey
		t.sc.next()
		t.decision.clear()
	default:
		t.decision.clear()
		t.sc.next()
	}
}

// attribute-key.ts

func (t *tokenizer) attributeKey() {
	v := t.decision.value()
	if equalsASCII(v, "=") || equalsASCII(v, "/") || equalsASCII(v, ">") || isWhitespace(v) {
		t.token("AttributeKey", t.acc.str(), false, true)
		t.clearBoth()
		t.context = ctxAttributes
		return
	}
	t.accumulate()
}

// attribute-value.ts

func (t *tokenizer) attributeValue() {
	v := t.decision.value()
	switch {
	case equalsASCII(v, `"`) || equalsASCII(v, "'"):
		t.wrapper = append([]uint16(nil), v...)
		index := t.sc.position()
		t.tokenAt("AttributeValueWrapperStart", t.str(v), Range{index, index + 1})
		t.clearBoth()
		t.context = ctxAttributeValueWrapped
		t.sc.next()
	case equalsASCII(v, ">") || equalsASCII(v, "/"):
		t.clearBoth()
		t.context = ctxAttributes
	case !isWhitespace(v):
		t.acc.replace(&t.decision)
		t.decision.clear()
		t.context = ctxAttributeValueBare
		t.sc.next()
	default:
		t.decision.clear()
		t.sc.next()
	}
}

// attribute-value-bare.ts

func (t *tokenizer) attributeValueBare() {
	v := t.decision.value()
	if isWhitespace(v) || equalsASCII(v, ">") || equalsASCII(v, "/") {
		t.token("AttributeValue", t.acc.str(), false, true)
		t.clearBoth()
		t.context = ctxAttributes
		return
	}
	t.accumulate()
}

// attribute-value-wrapped.ts

func (t *tokenizer) attributeValueWrapped() {
	if !equalUnits(t.decision.value(), t.wrapper) {
		t.accumulate()
		return
	}
	r, loc := t.position(false)
	t.push(&Token{Type: "AttributeValue", Value: t.acc.str(), Range: r, Loc: loc, HasTemplates: true})
	t.tokenAt("AttributeValueWrapperEnd", t.decision.str(), Range{r[1], r[1] + 1})
	t.clearBoth()
	t.context = ctxAttributes
	t.sc.next()
	t.wrapper = nil
}

func equalUnits(a, b []uint16) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// open-tag-end.ts

func (t *tokenizer) openTagEnd() {
	if !equalsASCII(t.decision.value(), ">") {
		t.accumulate()
		return
	}
	name := t.openTagEndTagName
	t.token(endTokenType(name), t.acc.str()+t.decision.str(), true, false)
	t.clearBoth()
	switch {
	case name.set && name.value == "script":
		t.context = ctxScriptContent
	case name.set && name.value == "style":
		t.context = ctxStyleContent
	case name.set && isPrototypeName(name.value):
		t.context = ctxNone
	default:
		t.context = ctxData
	}
	t.sc.next()
	t.openTagEndTagName = optionalString{}
}

// script-tag-content.ts and style-tag-content.ts

func (t *tokenizer) tagContent(isClosing func([]uint16) bool, contentType, closeType string) {
	v := t.decision.value()
	if equalsASCII(v, "<") || equalsASCII(v, "</") || isIncompleteClosingTag(v) {
		t.sc.next()
		return
	}
	if !isClosing(v) {
		t.accumulate()
		return
	}
	if t.acc.length() != 0 {
		t.token(contentType, t.acc.str(), false, true)
	}
	index := t.sc.position()
	t.tokenAt(closeType, t.decision.str(), Range{index - (t.decision.length() - 1), index + 1})
	t.clearBoth()
	t.context = ctxData
	t.sc.next()
}

// comment-content.ts

func (t *tokenizer) commentContent() {
	v := t.decision.value()
	switch {
	case equalsASCII(v, "-") || equalsASCII(v, "--"):
		t.sc.next()
	case equalsASCII(v, "-->"):
		r, loc := t.position(false)
		t.push(&Token{Type: "CommentContent", Value: t.acc.str(), Range: r, Loc: loc, HasTemplates: true})
		t.tokenAt("CommentClose", t.decision.str(), Range{r[1], r[1] + 3})
		t.clearBoth()
		t.context = ctxData
		t.sc.next()
	default:
		t.accumulate()
	}
}

// doctype-start.ts

func (t *tokenizer) doctypeOpen() {
	v := t.decision.value()
	switch {
	case isWhitespace(v):
		t.token("DoctypeOpen", t.acc.str(), false, false)
		t.clearBoth()
		t.context = ctxDoctypeAttributes
	case equalsASCII(v, ">"):
		t.token("DoctypeOpen", t.acc.str(), false, false)
		t.clearBoth()
		t.context = ctxDoctypeClose
	default:
		t.decision.clear()
		t.sc.next()
	}
}

// doctype-end.ts

func (t *tokenizer) doctypeClose() {
	t.token("DoctypeClose", t.decision.str(), true, false)
	t.clearBoth()
	t.context = ctxData
	t.sc.next()
}

// doctype-attributes.ts

func (t *tokenizer) doctypeAttributes() {
	v := t.decision.value()
	switch {
	case equalsASCII(v, `"`) || equalsASCII(v, "'"):
		t.doctypeWrapper = append([]uint16(nil), v...)
		index := t.sc.position()
		t.tokenAt("DoctypeAttributeWrapperStart", t.str(v), Range{index, index + len(v)})
		t.clearBoth()
		t.context = ctxDoctypeAttributeWrapped
		t.sc.next()
	case equalsASCII(v, ">"):
		t.clearBoth()
		t.context = ctxDoctypeClose
	case !isWhitespace(v):
		t.acc.replace(&t.decision)
		t.decision.clear()
		t.context = ctxDoctypeAttributeBare
		t.sc.next()
	default:
		t.decision.clear()
		t.sc.next()
	}
}

// doctype-attribute-wrapped.ts

func (t *tokenizer) doctypeAttributeWrapped() {
	if !equalUnits(t.decision.value(), t.doctypeWrapper) {
		t.accumulate()
		return
	}
	r, loc := t.position(false)
	t.push(&Token{Type: "DoctypeAttributeValue", Value: t.acc.str(), Range: r, Loc: loc})
	t.tokenAt("DoctypeAttributeWrapperEnd", t.decision.str(), Range{r[1], r[1] + 1})
	t.clearBoth()
	t.context = ctxDoctypeAttributes
	t.sc.next()
	t.doctypeWrapper = nil
}

// doctype-attribute-bare.ts

func (t *tokenizer) doctypeAttributeBare() {
	v := t.decision.value()
	if isWhitespace(v) || equalsASCII(v, ">") {
		t.token("DoctypeAttributeValue", t.acc.str(), false, false)
		t.clearBoth()
		t.context = ctxDoctypeAttributes
		return
	}
	t.accumulate()
}
