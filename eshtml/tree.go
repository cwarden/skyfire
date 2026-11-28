// This file is ported from es-html-parser 1.0.0-alpha.8
// (https://github.com/yeonjuan/es-html-parser),
// src/tree-constructor/construct-tree.ts and
// src/tree-constructor/handlers/*.ts.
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

type treeContextType int

const (
	treeTagContent treeContextType = iota
	treeTag
	treeTagName
	treeAttributes
	treeAttribute
	treeAttributeValue
	treeComment
	treeDoctype
	treeDoctypeAttributes
	treeDoctypeAttribute
	treeScriptTag
	treeStyleTag
)

type treeContext struct {
	typ    treeContextType
	parent *treeContext
}

type treeState struct {
	caret   int
	context *treeContext
	// current is the node that es-html-parser calls currentNode; its
	// parentRef is the Parent of its Base.
	current Node
}

var selfClosingTags = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true,
	"keygen": true, "link": true, "meta": true, "param": true, "source": true, "track": true, "wbr": true,
}

func nodeFrom(tok *Token) *Simple {
	return &Simple{Base: Base{Range: tok.Range, Loc: tok.Loc}, typ: tok.Type, Value: tok.Value, HasTemplates: tok.HasTemplates}
}

// updateNodeEnd sets the end of a node to the end of a token.
func updateNodeEnd(b *Base, tok *Token) {
	b.Range[1] = tok.Range[1]
	b.Loc.End = tok.Loc.End
}

func constructTree(tokens []*Token) *Document {
	doc := &Document{}
	if len(tokens) > 0 {
		first, last := tokens[0], tokens[len(tokens)-1]
		doc.Range = Range{0, last.Range[1]}
		doc.Loc = SourceLocation{Start: first.Loc.Start, End: last.Loc.End}
	}
	if len(tokens) == 0 {
		doc.Loc.End.Line = 1
	}
	doc.Loc.Start.Line = 1
	doc.Children = []Node{}
	s := &treeState{context: &treeContext{typ: treeTagContent}, current: doc}
	for s.caret < len(tokens) {
		s.construct(tokens[s.caret])
	}
	return doc
}

func (s *treeState) push(typ treeContextType) {
	s.context = &treeContext{typ: typ, parent: s.context}
}

func (s *treeState) pop() { s.context = s.context.parent }

// popNode makes the parent of the current node current.
func (s *treeState) popNode() {
	switch n := s.current.(type) {
	case *Tag:
		s.current = n.Parent
	case *ScriptTag:
		s.current = n.Parent
	case *CommentNode:
		s.current = n.Parent
	case *Doctype:
		s.current = n.Parent
	}
}

func (s *treeState) appendChild(n Node) {
	switch c := s.current.(type) {
	case *Document:
		c.Children = append(c.Children, n)
	case *Tag:
		c.Children = append(c.Children, n)
	}
}

func (s *treeState) construct(tok *Token) {
	switch s.context.typ {
	case treeTagContent:
		s.tagContent(tok)
	case treeTag:
		s.tag(tok)
	case treeTagName:
		if tok.Type == "OpenTagStart" {
			s.current.(*Tag).Name = parseOpenTagName(encode(tok.Value))
			s.pop()
		}
		s.caret++
	case treeAttributes:
		s.attributes(tok)
	case treeAttribute:
		s.attribute(tok)
	case treeAttributeValue:
		s.attributeValue(tok)
	case treeComment:
		s.comment(tok)
	case treeDoctype:
		s.doctype(tok)
	case treeDoctypeAttributes:
		s.doctypeAttributes(tok)
	case treeDoctypeAttribute:
		s.doctypeAttribute(tok)
	case treeScriptTag:
		s.scriptTag(tok, "OpenScriptTagStart", "OpenScriptTagEnd", "ScriptTagContent", "CloseScriptTag")
	case treeStyleTag:
		s.scriptTag(tok, "OpenStyleTagStart", "OpenStyleTagEnd", "StyleTagContent", "CloseStyleTag")
	}
}

// tag-content.ts

func (s *treeState) tagContent(tok *Token) {
	switch tok.Type {
	case "OpenScriptTagStart", "OpenStyleTagStart":
		typ, ctx := "ScriptTag", treeScriptTag
		if tok.Type == "OpenStyleTagStart" {
			typ, ctx = "StyleTag", treeStyleTag
		}
		n := &ScriptTag{Base: Base{Range: tok.Range, Loc: tok.Loc, Parent: s.current}, typ: typ, Attributes: []*Attribute{}}
		s.appendChild(n)
		s.current = n
		s.push(ctx)
	case "OpenTagStart":
		n := &Tag{Base: Base{Range: tok.Range, Loc: tok.Loc, Parent: s.current}, Attributes: []*Attribute{}, Children: []Node{}}
		s.appendChild(n)
		s.current = n
		s.push(treeTag)
	case "Text":
		s.appendChild(nodeFrom(tok))
		s.caret++
	case "CloseTag":
		name := parseCloseTagName(tok.Value)
		if tag, ok := s.current.(*Tag); !ok || tag.OpenStart == nil || name != tag.Name {
			s.caret++
			return
		}
		s.pop()
	case "CommentOpen":
		n := &CommentNode{Base: Base{Range: tok.Range, Loc: tok.Loc, Parent: s.current}}
		s.appendChild(n)
		s.current = n
		s.push(treeComment)
	case "DoctypeOpen":
		n := &Doctype{Base: Base{Range: tok.Range, Loc: tok.Loc, Parent: s.current}, Attributes: []*DoctypeAttribute{}}
		s.appendChild(n)
		s.current = n
		s.push(treeDoctype)
	default:
		s.caret++
	}
}

// tag.ts

func (s *treeState) tag(tok *Token) {
	n := s.current.(*Tag)
	switch tok.Type {
	case "OpenTagStart":
		n.OpenStart = nodeFrom(tok)
		s.push(treeTagName)
	case "AttributeKey", "AttributeAssignment":
		s.push(treeAttributes)
	case "OpenTagEnd":
		n.OpenEnd = nodeFrom(tok)
		updateNodeEnd(&n.Base, tok)
		selfClosing := selfClosingTags[n.Name] || n.OpenEnd.Value == "/>"
		n.SelfClosing = &selfClosing
		if selfClosing {
			s.popNode()
			s.pop()
		} else {
			s.push(treeTagContent)
		}
		s.caret++
	case "CloseTag":
		n.Close = nodeFrom(tok)
		updateNodeEnd(&n.Base, tok)
		s.popNode()
		s.pop()
		s.caret++
	default:
		s.caret++
	}
}

func (s *treeState) attributeList() *[]*Attribute {
	switch n := s.current.(type) {
	case *Tag:
		return &n.Attributes
	case *ScriptTag:
		return &n.Attributes
	}
	return nil
}

func (s *treeState) lastAttribute() *Attribute {
	list := *s.attributeList()
	return list[len(list)-1]
}

// attributes.ts

func (s *treeState) attributes(tok *Token) {
	switch tok.Type {
	case "AttributeKey", "AttributeAssignment":
		list := s.attributeList()
		*list = append(*list, &Attribute{Base: Base{Range: tok.Range, Loc: tok.Loc}})
		s.push(treeAttribute)
	case "OpenTagEnd", "OpenStyleTagEnd", "OpenScriptTagEnd":
		s.pop()
	default:
		s.caret++
	}
}

// attribute.ts

func (s *treeState) attribute(tok *Token) {
	switch tok.Type {
	case "OpenTagEnd", "OpenScriptTagEnd", "OpenStyleTagEnd":
		s.pop()
	case "AttributeKey":
		a := s.lastAttribute()
		if a.Key != nil || a.Value != nil {
			s.pop()
			return
		}
		a.Key = nodeFrom(tok)
		s.caret++
	case "AttributeAssignment":
		a := s.lastAttribute()
		if a.Value != nil {
			s.pop()
			return
		}
		s.push(treeAttributeValue)
		s.caret++
	default:
		s.caret++
	}
}

// attribute-value.ts

func (s *treeState) attributeValue(tok *Token) {
	switch tok.Type {
	case "OpenTagEnd", "AttributeKey", "AttributeAssignment", "OpenScriptTagEnd", "OpenStyleTagEnd":
		s.pop()
	case "AttributeValue":
		a := s.lastAttribute()
		a.Value = nodeFrom(tok)
		updateNodeEnd(&a.Base, tok)
		s.caret++
	case "AttributeValueWrapperStart":
		a := s.lastAttribute()
		a.StartWrapper = nodeFrom(tok)
		if a.Key == nil {
			a.Range = tok.Range
			a.Loc = tok.Loc
		}
		s.caret++
	case "AttributeValueWrapperEnd":
		a := s.lastAttribute()
		a.EndWrapper = nodeFrom(tok)
		updateNodeEnd(&a.Base, tok)
		s.caret++
	default:
		s.caret++
	}
}

// comment.ts

func (s *treeState) comment(tok *Token) {
	n := s.current.(*CommentNode)
	switch tok.Type {
	case "CommentOpen":
		n.Open = nodeFrom(tok)
	case "CommentContent":
		n.Value = nodeFrom(tok)
	case "CommentClose":
		n.Close = nodeFrom(tok)
		updateNodeEnd(&n.Base, tok)
		s.popNode()
		s.pop()
	}
	s.caret++
}

// doctype.ts

func (s *treeState) doctype(tok *Token) {
	n := s.current.(*Doctype)
	switch tok.Type {
	case "DoctypeOpen":
		n.Open = nodeFrom(tok)
		s.caret++
	case "DoctypeClose":
		n.Close = nodeFrom(tok)
		updateNodeEnd(&n.Base, tok)
		s.popNode()
		s.pop()
		s.caret++
	case "DoctypeAttributeWrapperStart", "DoctypeAttributeValue":
		s.push(treeDoctypeAttributes)
	default:
		s.caret++
	}
}

// doctype-attributes.ts

func (s *treeState) doctypeAttributes(tok *Token) {
	switch tok.Type {
	case "DoctypeClose":
		s.pop()
	case "DoctypeAttributeWrapperStart", "DoctypeAttributeValue":
		n := s.current.(*Doctype)
		n.Attributes = append(n.Attributes, &DoctypeAttribute{Base: Base{Range: tok.Range, Loc: tok.Loc}})
		s.push(treeDoctypeAttribute)
	default:
		s.caret++
	}
}

// doctype-attribute.ts

func (s *treeState) doctypeAttribute(tok *Token) {
	n := s.current.(*Doctype)
	a := n.Attributes[len(n.Attributes)-1]
	switch tok.Type {
	case "DoctypeClose":
		s.pop()
	case "DoctypeAttributeWrapperStart":
		if a.Value != nil {
			s.pop()
			return
		}
		a.StartWrapper = nodeFrom(tok)
		a.Range = tok.Range
		s.caret++
	case "DoctypeAttributeWrapperEnd":
		a.EndWrapper = nodeFrom(tok)
		updateNodeEnd(&a.Base, tok)
		s.pop()
		s.caret++
	case "DoctypeAttributeValue":
		if a.Value != nil {
			s.pop()
			return
		}
		a.Value = nodeFrom(tok)
		if a.StartWrapper == nil {
			a.Range = tok.Range
		}
		s.caret++
	default:
		s.caret++
	}
}

// script-tag.ts and style-tag.ts

func (s *treeState) scriptTag(tok *Token, openStart, openEnd, content, closeType string) {
	n := s.current.(*ScriptTag)
	switch tok.Type {
	case openStart:
		n.OpenStart = nodeFrom(tok)
		updateNodeEnd(&n.Base, tok)
		s.caret++
	case "AttributeKey", "AttributeAssignment":
		s.push(treeAttributes)
	case openEnd:
		n.OpenEnd = nodeFrom(tok)
		updateNodeEnd(&n.Base, tok)
		s.caret++
	case content:
		n.Value = nodeFrom(tok)
		updateNodeEnd(&n.Base, tok)
		s.caret++
	case closeType:
		n.Close = nodeFrom(tok)
		updateNodeEnd(&n.Base, tok)
		s.popNode()
		s.pop()
		s.caret++
	default:
		s.caret++
	}
}
