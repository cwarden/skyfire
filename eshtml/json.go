package eshtml

import (
	"strconv"
	"unicode/utf8"
)

// MarshalJSON writes the program as JSON.stringify writes the Program that
// @html-eslint/parser returns: the same properties in the same order.
// Parent links, which ESLint adds later, are not written.
func (p *Program) MarshalJSON() ([]byte, error) {
	w := &jsonWriter{}
	w.node(p)
	return w.buf, nil
}

type jsonWriter struct {
	buf   []byte
	first bool
}

func (w *jsonWriter) raw(s string) { w.buf = append(w.buf, s...) }

func (w *jsonWriter) open() {
	w.raw("{")
	w.first = true
}

func (w *jsonWriter) close() { w.raw("}") }

func (w *jsonWriter) key(k string) {
	if !w.first {
		w.raw(",")
	}
	w.first = false
	w.str(k)
	w.raw(":")
}

// str writes a string as JSON.stringify does: it escapes ", \ and the
// control characters below U+0020 and nothing else.
func (w *jsonWriter) str(s string) {
	w.raw(`"`)
	for i := 0; i < len(s); {
		c := s[i]
		if c >= 0x80 {
			_, size := utf8.DecodeRuneInString(s[i:])
			w.buf = append(w.buf, s[i:i+size]...)
			i += size
			continue
		}
		switch c {
		case '"':
			w.raw(`\"`)
		case '\\':
			w.raw(`\\`)
		case '\b':
			w.raw(`\b`)
		case '\f':
			w.raw(`\f`)
		case '\n':
			w.raw(`\n`)
		case '\r':
			w.raw(`\r`)
		case '\t':
			w.raw(`\t`)
		default:
			if c < 0x20 {
				w.raw(`\u00`)
				w.raw(string("0123456789abcdef"[c>>4]))
				w.raw(string("0123456789abcdef"[c&15]))
			} else {
				w.buf = append(w.buf, c)
			}
		}
		i++
	}
	w.raw(`"`)
}

func (w *jsonWriter) int(n int) { w.buf = strconv.AppendInt(w.buf, int64(n), 10) }

func (w *jsonWriter) rng(r Range) {
	w.raw("[")
	w.int(r[0])
	w.raw(",")
	w.int(r[1])
	w.raw("]")
}

func (w *jsonWriter) pos(p Position) {
	w.raw(`{"line":`)
	w.int(p.Line)
	w.raw(`,"column":`)
	w.int(p.Column)
	w.raw("}")
}

func (w *jsonWriter) loc(l SourceLocation) {
	w.raw(`{"start":`)
	w.pos(l.Start)
	w.raw(`,"end":`)
	w.pos(l.End)
	w.raw("}")
}

// typ writes the type property; the start and end tokens of elements
// named after Object.prototype properties have a function (left out) or an
// object as their type.
func (w *jsonWriter) typ(t string) {
	switch t {
	case typeFunction:
	case typeObject:
		w.key("type")
		w.raw("{}")
	default:
		w.key("type")
		w.str(t)
	}
}

func (w *jsonWriter) nodes(list []Node) {
	w.raw("[")
	for i, n := range list {
		if i > 0 {
			w.raw(",")
		}
		w.node(n)
	}
	w.raw("]")
}

func (w *jsonWriter) simple(k string, s *Simple) {
	if s != nil {
		w.key(k)
		w.node(s)
	}
}

func (w *jsonWriter) head(n Node) {
	w.open()
	w.typ(n.Type())
	w.key("range")
	w.rng(n.GetRange())
	w.key("loc")
	w.loc(n.GetLoc())
}

func (w *jsonWriter) node(n Node) {
	switch n := n.(type) {
	case *Program:
		w.open()
		w.key("type")
		w.str("Program")
		w.key("body")
		w.nodes(n.Body)
		w.key("loc")
		w.loc(n.Loc)
		w.key("range")
		w.rng(n.Range)
		w.key("tokens")
		w.raw("[")
		for i, t := range n.Tokens {
			if i > 0 {
				w.raw(",")
			}
			w.token(t)
		}
		w.raw("]")
		w.key("comments")
		w.raw("[")
		for i, c := range n.Comments {
			if i > 0 {
				w.raw(",")
			}
			w.open()
			w.key("type")
			w.str(c.Type)
			w.key("range")
			w.rng(c.Range)
			w.key("loc")
			w.loc(c.Loc)
			w.key("value")
			w.str(c.Value)
			w.close()
		}
		w.raw("]")
		w.close()
	case *Document:
		w.open()
		w.key("type")
		w.str("Document")
		w.key("range")
		w.rng(n.Range)
		w.key("children")
		w.nodes(n.Children)
		w.key("loc")
		w.loc(n.Loc)
		w.close()
	case *Tag:
		w.head(n)
		w.key("attributes")
		w.attributes(n.Attributes)
		w.key("children")
		w.nodes(n.Children)
		if n.OpenStart != nil {
			w.simple("openStart", n.OpenStart)
			w.key("name")
			w.str(n.Name)
		}
		w.simple("openEnd", n.OpenEnd)
		if n.SelfClosing != nil {
			w.key("selfClosing")
			w.raw(strconv.FormatBool(*n.SelfClosing))
		}
		w.simple("close", n.Close)
		w.close()
	case *ScriptTag:
		w.head(n)
		w.key("attributes")
		w.attributes(n.Attributes)
		w.simple("openStart", n.OpenStart)
		w.simple("openEnd", n.OpenEnd)
		w.simple("value", n.Value)
		w.simple("close", n.Close)
		w.close()
	case *Attribute:
		w.head(n)
		w.simple("key", n.Key)
		w.simple("startWrapper", n.StartWrapper)
		w.simple("value", n.Value)
		w.simple("endWrapper", n.EndWrapper)
		w.close()
	case *CommentNode:
		w.head(n)
		w.simple("open", n.Open)
		w.simple("value", n.Value)
		w.simple("close", n.Close)
		w.close()
	case *Doctype:
		w.head(n)
		w.key("attributes")
		w.raw("[")
		for i, a := range n.Attributes {
			if i > 0 {
				w.raw(",")
			}
			w.node(a)
		}
		w.raw("]")
		w.simple("open", n.Open)
		w.simple("close", n.Close)
		w.close()
	case *DoctypeAttribute:
		w.head(n)
		w.simple("startWrapper", n.StartWrapper)
		w.simple("value", n.Value)
		w.simple("endWrapper", n.EndWrapper)
		w.close()
	case *Simple:
		w.open()
		w.typ(n.typ)
		w.key("value")
		w.str(n.Value)
		w.key("loc")
		w.loc(n.Loc)
		w.key("range")
		w.rng(n.Range)
		if n.HasTemplates {
			w.key("templates")
			w.raw("[]")
		}
		w.close()
	}
}

func (w *jsonWriter) attributes(list []*Attribute) {
	w.raw("[")
	for i, a := range list {
		if i > 0 {
			w.raw(",")
		}
		w.node(a)
	}
	w.raw("]")
}

func (w *jsonWriter) token(t *Token) {
	w.open()
	w.typ(t.Type)
	w.key("value")
	w.str(t.Value)
	w.key("range")
	w.rng(t.Range)
	w.key("loc")
	w.loc(t.Loc)
	if t.HasTemplates {
		w.key("templates")
		w.raw("[]")
	}
	w.close()
}
