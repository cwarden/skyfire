// This file is ported from es-html-parser 1.0.0-alpha.8
// (https://github.com/yeonjuan/es-html-parser), src/tokenizer/chars.ts,
// chars-buffer.ts and source-code.ts, and src/utils/get-line-info.ts.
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
	"sort"
	"unicode/utf16"
)

// chars is es-html-parser's Chars: a piece of the source with its range.
// The JavaScript objects are mutable and shared between buffers, and
// concat changes them in place; *chars keeps that behavior. The value is
// held as a slice of the source while the concatenated pieces are
// adjacent, and copied otherwise, so that accumulating a long text costs
// linear time.
type chars struct {
	src *sourceCode
	// lo and hi delimit the value in src.text while mat is nil.
	lo, hi int
	mat    []uint16
	r0, r1 int
}

func (c *chars) value() []uint16 {
	if c.mat != nil {
		return c.mat
	}
	return c.src.text[c.lo:c.hi]
}

func (c *chars) length() int {
	if c.mat != nil {
		return len(c.mat)
	}
	return c.hi - c.lo
}

func (c *chars) concat(other *chars) {
	if c.mat == nil && other.mat == nil && c.src == other.src && c.hi == other.lo {
		c.hi = other.hi
	} else {
		v := append([]uint16(nil), c.value()...)
		c.mat = append(v, other.value()...)
	}
	c.r1 = other.r1
}

// equals reports whether the value is the ASCII string s.
func (c *chars) equals(s string) bool {
	return equalsASCII(c.value(), s)
}

func equalsASCII(v []uint16, s string) bool {
	if len(v) != len(s) {
		return false
	}
	for i := range v {
		if v[i] != uint16(s[i]) {
			return false
		}
	}
	return true
}

// charsBuffer is es-html-parser's CharsBuffer. Template ranges are not
// supported, so no chars is a template and concat always merges into the
// last element.
type charsBuffer struct {
	list []*chars
}

func (b *charsBuffer) last() *chars {
	if len(b.list) == 0 {
		return nil
	}
	return b.list[len(b.list)-1]
}

func (b *charsBuffer) first() *chars {
	if len(b.list) == 0 {
		return nil
	}
	return b.list[0]
}

func (b *charsBuffer) concat(c *chars) {
	if last := b.last(); last != nil {
		last.concat(c)
		return
	}
	b.list = append(b.list, c)
}

func (b *charsBuffer) concatBuffer(other *charsBuffer) {
	last, first := b.last(), other.first()
	if last != nil && first != nil {
		last.concat(first)
		b.list = append(b.list, other.list[1:]...)
		return
	}
	b.list = append(b.list, other.list...)
}

func (b *charsBuffer) length() int {
	n := 0
	for _, c := range b.list {
		n += c.length()
	}
	return n
}

func (b *charsBuffer) clear() { b.list = nil }

func (b *charsBuffer) value() []uint16 {
	switch len(b.list) {
	case 0:
		return nil
	case 1:
		return b.list[0].value()
	}
	var v []uint16
	for _, c := range b.list {
		v = append(v, c.value()...)
	}
	return v
}

func (b *charsBuffer) str() string { return string(utf16.Decode(b.value())) }

func (b *charsBuffer) replace(other *charsBuffer) {
	b.list = append([]*chars(nil), other.list...)
}

// sourceCode is es-html-parser's SourceCode: the source as UTF-16 code
// units and a cursor over its characters. es-html-parser makes one Chars
// object per code unit up front; this port makes them as the cursor reaches
// them and keeps the one at the cursor, so that reading the same position
// twice gives the same object, as it does in JavaScript.
type sourceCode struct {
	text      []uint16
	index     int
	cur       *chars
	curIndex  int
	lineStart []int
}

func newSourceCode(text []uint16) *sourceCode {
	s := &sourceCode{text: text, curIndex: -1}
	s.lineStart = lineStarts(text)
	return s
}

func (s *sourceCode) current() *chars {
	if s.curIndex != s.index || s.cur == nil {
		s.cur = &chars{src: s, lo: s.index, hi: s.index + 1, r0: s.index, r1: s.index + 1}
		s.curIndex = s.index
	}
	return s.cur
}

func (s *sourceCode) next() { s.index++ }

func (s *sourceCode) prev() { s.index-- }

func (s *sourceCode) isEOF() bool { return s.index >= len(s.text) }

// position is index() of es-html-parser's SourceCode.
func (s *sourceCode) position() int {
	return s.current().r1 - 1
}

func (s *sourceCode) locationOf(r Range) SourceLocation {
	return SourceLocation{Start: s.lineInfo(r[0]), End: s.lineInfo(r[1])}
}

func isNewLine(c uint16) bool {
	return c == 10 || c == 13 || c == 0x2028 || c == 0x2029
}

// lineStarts returns the offsets at which lines start, after line breaks
// as acorn counts them: \r\n, \n, \r, U+2028 and U+2029.
func lineStarts(text []uint16) []int {
	starts := []int{0}
	for i := 0; i < len(text); i++ {
		c := text[i]
		if !isNewLine(c) {
			continue
		}
		if c == 13 && i+1 < len(text) && text[i+1] == 10 {
			i++
		}
		starts = append(starts, i+1)
	}
	return starts
}

// lineInfo gives the line (1-based) and column (0-based, in UTF-16 code
// units) of an offset, as es-html-parser's getLineInfo does: it counts the
// line breaks that end before the offset, and a \r directly before an
// offset that points at the \n of a \r\n ends a line by itself.
// getLineInfo scans from the start of the source for every offset; this
// uses a table of line starts.
func (s *sourceCode) lineInfo(offset int) Position {
	line := sort.Search(len(s.lineStart), func(i int) bool { return s.lineStart[i] > offset }) - 1
	start := s.lineStart[line]
	if offset > 0 && offset < len(s.text) && s.text[offset-1] == 13 && s.text[offset] == 10 {
		return Position{Line: line + 2, Column: 0}
	}
	return Position{Line: line + 1, Column: offset - start}
}
