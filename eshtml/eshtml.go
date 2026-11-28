// Package eshtml parses HTML into the tree that @html-eslint/parser 0.34.0
// gives ESLint, which es-html-parser 1.0.0-alpha.8 builds. It is a port of
// es-html-parser (MIT License, Copyright (c) 2022 YeonJuan; the full text
// is in LICENSE-es-html-parser) and of @html-eslint/parser's
// parseForESLint, visitor keys and traversal (MIT License, Copyright (c)
// 2020 YeonJuan; LICENSE-html-eslint-parser).
//
// es-html-parser is not an HTML5 parser, and the port keeps its behavior:
// tag names are lowercased; a close tag closes the current element only when
// the names match, and is ignored otherwise; elements are never closed
// implicitly; area, base, br, col, embed, hr, img, input, keygen, link,
// meta, param, source, track and wbr, and any element whose start tag ends
// in "/>", have no content; "/" ends an unquoted attribute value and the
// attribute list, and the rest of the start tag up to ">" becomes the
// OpenTagEnd value; only script and style hold raw text; <![CDATA[ is text,
// and the tags inside it are parsed; character references are not decoded;
// a comment ends at "-->" only when the run of "-" before ">" has a length
// of 2, 5, 8 and so on; when the source ends inside a start tag, close tag,
// comment, doctype, or script or style content, the unfinished part gives
// no token.
//
// Ranges are offsets in UTF-16 code units, lines are counted as acorn
// counts them (\r\n, \n, \r, U+2028 and U+2029) and columns are 0-based
// UTF-16 code units. es-html-parser computes each location by scanning the
// source from its start; this port uses a table of line starts, with the
// same results.
//
// Template engine syntax (@html-eslint/parser's templateEngineSyntax
// option, es-html-parser's templateRanges) is not supported; Salesforce
// Code Analyzer does not set it. Tokens and nodes that have a templates
// property in es-html-parser have an empty one here, as they do there
// without template ranges.
package eshtml

import (
	"unicode/utf16"
)

func encode(s string) []uint16 { return utf16.Encode([]rune(s)) }

// Parse parses HTML as @html-eslint/parser's parseForESLint does and
// returns its Program. The caller removes a byte order mark first, as ESLint
// does. Parse returns an *Error with es-html-parser's message for the
// inputs that es-html-parser throws on: a close tag that contains \r,
// U+2028 or U+2029 ("Unable to parse close tag name. ..."), and elements
// named "constructor" or "__proto__", for which es-html-parser looks up a
// tokenizer context that does not exist ("Cannot read properties of
// undefined (reading 'parse')").
func Parse(text string) (program *Program, err error) {
	defer func() {
		if r := recover(); r != nil {
			t, ok := r.(throw)
			if !ok {
				panic(r)
			}
			program, err = nil, t.err
		}
	}()
	t := tokenize(encode(text))
	doc := constructTree(t.tokens)
	program = &Program{Base: Base{Range: doc.Range, Loc: doc.Loc}, Body: []Node{doc}, Tokens: []*Token{}, Comments: []*Comment{}}
	for _, tok := range t.tokens {
		switch tok.Type {
		case "CommentContent", "CommentOpen", "CommentClose":
			continue
		}
		program.Tokens = append(program.Tokens, tok)
	}
	setParents(program)
	Walk(program, func(n Node) bool {
		if s, ok := n.(*Simple); ok && s.typ == "CommentContent" {
			program.Comments = append(program.Comments, &Comment{Type: s.typ, Range: s.Range, Loc: s.Loc, Value: s.Value})
		}
		return true
	})
	return program, nil
}

// setParents sets the parent of every node below n along the visitor keys,
// as ESLint does while it traverses the tree.
func setParents(n Node) {
	n.EachChild(func(c Node) {
		c.setParent(n)
		setParents(c)
	})
}
