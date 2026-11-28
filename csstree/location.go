package csstree

import "unicode/utf8"

// locator converts byte offsets to CSSTree positions: UTF-16 offsets and
// the lines and columns of CSSTree's OffsetToLocation (lib/tokenizer of
// CSSTree, MIT license), which count "\n", "\r\n", "\r" and "\f" as line
// breaks and columns in UTF-16 code units from 1.
type locator struct {
	offset []int32
	line   []int32
	column []int32
}

func newLocator(src string) *locator {
	n := len(src)
	l := &locator{
		offset: make([]int32, n+1),
		line:   make([]int32, n+1),
		column: make([]int32, n+1),
	}
	line, column, u16 := int32(1), int32(1), int32(0)
	for i := 0; i < n; {
		c := src[i]
		r, size := rune(c), 1
		if c >= 0x80 {
			r, size = utf8.DecodeRuneInString(src[i:])
		}
		for k := 0; k < size && i+k < n; k++ {
			l.offset[i+k] = u16
			l.line[i+k] = line
			l.column[i+k] = column
		}
		units := int32(1)
		if r >= 0x10000 {
			units = 2
		}
		u16 += units
		column += units
		if c == '\n' || c == '\r' || c == '\f' {
			if c == '\r' && i+1 < n && src[i+1] == '\n' {
				i++
				l.offset[i] = u16
				l.line[i] = line
				l.column[i] = column
				u16++
			}
			line++
			column = 1
		}
		i += size
	}
	l.offset[n] = u16
	l.line[n] = line
	l.column[n] = column
	return l
}

func (l *locator) position(b int) Position {
	return Position{Offset: int(l.offset[b]), Line: int(l.line[b]), Column: int(l.column[b])}
}

func (l *locator) loc(start, end int) *Loc {
	return &Loc{Start: l.position(start), End: l.position(end)}
}
