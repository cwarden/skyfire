// The visitor keys in this file and Parse in eshtml.go are ported from
// @html-eslint/parser 0.34.0 (https://github.com/yeonjuan/html-eslint),
// lib/visitor-keys.js, lib/parser.js and lib/traverse.js, which are under
// the MIT License, Copyright (c) 2020 YeonJuan; the full text is in
// LICENSE-html-eslint-parser.

package eshtml

// Position is a line (1-based) and column (0-based, in UTF-16 code units).
type Position struct {
	Line   int
	Column int
}

// SourceLocation is the start and end of a node or token.
type SourceLocation struct {
	Start Position
	End   Position
}

// Range is the start and end offsets of a node or token, in UTF-16 code
// units, as in JavaScript strings.
type Range [2]int

// Node is a node of the tree, with ESLint's view of it: its type, range,
// location, parent (set by Parse along the visitor keys, as ESLint sets
// node.parent), children in visitor key order, and properties by name.
type Node interface {
	Type() string
	GetRange() Range
	GetLoc() SourceLocation
	GetParent() Node
	// EachChild calls f for each child node in the order of VisitorKeys.
	// Absent children are skipped.
	EachChild(f func(Node))
	// Prop returns the value of the property with the given name, as the
	// JavaScript object has it: a string, a bool, a Node, a []Node, or
	// false when the node has no such property. The type, range, loc and
	// parent properties are not available through Prop.
	Prop(name string) (any, bool)
	setParent(Node)
}

// VisitorKeys are @html-eslint/parser 0.34.0's visitor keys: for each node
// type, the properties that hold child nodes.
var VisitorKeys = map[string][]string{
	"Program":                      {"body"},
	"Document":                     {"children"},
	"Attribute":                    {"key", "startWrapper", "endWrapper", "value"},
	"AttributeKey":                 {},
	"AttributeValue":               {},
	"AttributeValueWrapperEnd":     {},
	"AttributeValueWrapperStart":   {},
	"CloseScriptTag":               {},
	"CloseStyleTag":                {},
	"CloseTag":                     {},
	"Comment":                      {"open", "close", "value"},
	"CommentContent":               {},
	"CommentOpen":                  {},
	"CommentClose":                 {},
	"Doctype":                      {"open", "close", "attributes"},
	"DoctypeAttribute":             {"startWrapper", "value", "endWrapper"},
	"DoctypeAttributeValue":        {},
	"DoctypeAttributeWrapperEnd":   {},
	"DoctypeAttributeWrapperStart": {},
	"DoctypeOpen":                  {},
	"DoctypeClose":                 {},
	"OpenScriptTagEnd":             {},
	"OpenScriptTagStart":           {},
	"OpenStyleTagEnd":              {},
	"OpenStyleTagStart":            {},
	"OpenTagEnd":                   {},
	"OpenTagStart":                 {},
	"ScriptTag":                    {"attributes", "openStart", "openEnd", "close", "value"},
	"ScriptTagContent":             {},
	"StyleTag":                     {"attributes", "openStart", "openEnd", "close", "value"},
	"StyleTagContent":              {},
	"Tag":                          {"openStart", "openEnd", "close", "children", "attributes"},
	"Text":                         {},
}

// Base holds the properties every node has.
type Base struct {
	Range  Range
	Loc    SourceLocation
	Parent Node
}

func (b *Base) GetRange() Range        { return b.Range }
func (b *Base) GetLoc() SourceLocation { return b.Loc }
func (b *Base) GetParent() Node        { return b.Parent }
func (b *Base) setParent(p Node)       { b.Parent = p }

// Program is the root that @html-eslint/parser returns: the Document in
// Body, the tokens other than comment tokens, and the comments.
type Program struct {
	Base
	Body     []Node
	Tokens   []*Token
	Comments []*Comment
}

// Token is a token of es-html-parser's tokenizer.
type Token struct {
	Type  string
	Value string
	Range Range
	Loc   SourceLocation
	// HasTemplates reports whether the token has a templates property,
	// which is always empty since template ranges are not supported.
	HasTemplates bool
}

// Comment is an entry of Program.Comments: the CommentContent of an HTML
// comment, without the <!-- and -->.
type Comment struct {
	Type  string
	Range Range
	Loc   SourceLocation
	Value string
}

// Document is the root of es-html-parser's tree.
type Document struct {
	Base
	Children []Node
}

// Tag is an element other than script and style. Name is lowercased.
// OpenStart and Name are always set; OpenEnd and SelfClosing are nil when
// the source ends inside the start tag, and Close is nil for self-closing
// and unclosed elements.
type Tag struct {
	Base
	Attributes  []*Attribute
	Children    []Node
	OpenStart   *Simple
	Name        string
	OpenEnd     *Simple
	SelfClosing *bool
	Close       *Simple
}

// ScriptTag is a script element; StyleTag uses the same type with the type
// name "StyleTag".
type ScriptTag struct {
	Base
	typ        string
	Attributes []*Attribute
	OpenStart  *Simple
	OpenEnd    *Simple
	Value      *Simple
	Close      *Simple
}

// Attribute is an attribute of a start tag. Each part is nil when the
// source does not have it.
type Attribute struct {
	Base
	Key          *Simple
	StartWrapper *Simple
	Value        *Simple
	EndWrapper   *Simple
}

// CommentNode is an HTML comment in the tree. Value and Close are nil when
// the comment is not closed.
type CommentNode struct {
	Base
	Open  *Simple
	Value *Simple
	Close *Simple
}

// Doctype is a <!DOCTYPE> declaration.
type Doctype struct {
	Base
	Attributes []*DoctypeAttribute
	Open       *Simple
	Close      *Simple
}

// DoctypeAttribute is a word or a quoted string of a <!DOCTYPE>.
type DoctypeAttribute struct {
	Base
	StartWrapper *Simple
	Value        *Simple
	EndWrapper   *Simple
}

// Simple is a node made from a token (createNodeFrom): Text nodes and the
// parts of tags, attributes, comments and doctypes, such as OpenTagStart,
// AttributeKey and CommentContent.
type Simple struct {
	Base
	typ   string
	Value string
	// HasTemplates reports whether the node has a templates property,
	// which is always empty.
	HasTemplates bool
}

func (n *Program) Type() string          { return "Program" }
func (n *Document) Type() string         { return "Document" }
func (n *Tag) Type() string              { return "Tag" }
func (n *ScriptTag) Type() string        { return n.typ }
func (n *Attribute) Type() string        { return "Attribute" }
func (n *CommentNode) Type() string      { return "Comment" }
func (n *Doctype) Type() string          { return "Doctype" }
func (n *DoctypeAttribute) Type() string { return "DoctypeAttribute" }
func (n *Simple) Type() string           { return n.typ }

func each(f func(Node), nodes ...Node) {
	for _, n := range nodes {
		if n != nil {
			f(n)
		}
	}
}

// simple turns a nil *Simple into a nil Node.
func simple(s *Simple) Node {
	if s == nil {
		return nil
	}
	return s
}

func (n *Program) EachChild(f func(Node))  { each(f, n.Body...) }
func (n *Document) EachChild(f func(Node)) { each(f, n.Children...) }

func (n *Tag) EachChild(f func(Node)) {
	each(f, simple(n.OpenStart), simple(n.OpenEnd), simple(n.Close))
	each(f, n.Children...)
	for _, a := range n.Attributes {
		f(a)
	}
}

func (n *ScriptTag) EachChild(f func(Node)) {
	for _, a := range n.Attributes {
		f(a)
	}
	each(f, simple(n.OpenStart), simple(n.OpenEnd), simple(n.Close), simple(n.Value))
}

func (n *Attribute) EachChild(f func(Node)) {
	each(f, simple(n.Key), simple(n.StartWrapper), simple(n.EndWrapper), simple(n.Value))
}

func (n *CommentNode) EachChild(f func(Node)) {
	each(f, simple(n.Open), simple(n.Close), simple(n.Value))
}

func (n *Doctype) EachChild(f func(Node)) {
	each(f, simple(n.Open), simple(n.Close))
	for _, a := range n.Attributes {
		f(a)
	}
}

func (n *DoctypeAttribute) EachChild(f func(Node)) {
	each(f, simple(n.StartWrapper), simple(n.Value), simple(n.EndWrapper))
}

func (n *Simple) EachChild(func(Node)) {}

func nodeProp(s *Simple) (any, bool) {
	if s == nil {
		return nil, false
	}
	return s, true
}

func attributeList(list []*Attribute) []Node {
	nodes := make([]Node, len(list))
	for i, a := range list {
		nodes[i] = a
	}
	return nodes
}

func (n *Program) Prop(name string) (any, bool) {
	switch name {
	case "body":
		return n.Body, true
	case "tokens":
		return n.Tokens, true
	case "comments":
		return n.Comments, true
	}
	return nil, false
}

func (n *Document) Prop(name string) (any, bool) {
	if name == "children" {
		return n.Children, true
	}
	return nil, false
}

func (n *Tag) Prop(name string) (any, bool) {
	switch name {
	case "attributes":
		return attributeList(n.Attributes), true
	case "children":
		return n.Children, true
	case "openStart":
		return nodeProp(n.OpenStart)
	case "name":
		return n.Name, n.OpenStart != nil
	case "openEnd":
		return nodeProp(n.OpenEnd)
	case "selfClosing":
		if n.SelfClosing == nil {
			return nil, false
		}
		return *n.SelfClosing, true
	case "close":
		return nodeProp(n.Close)
	}
	return nil, false
}

func (n *ScriptTag) Prop(name string) (any, bool) {
	switch name {
	case "attributes":
		return attributeList(n.Attributes), true
	case "openStart":
		return nodeProp(n.OpenStart)
	case "openEnd":
		return nodeProp(n.OpenEnd)
	case "value":
		return nodeProp(n.Value)
	case "close":
		return nodeProp(n.Close)
	}
	return nil, false
}

func (n *Attribute) Prop(name string) (any, bool) {
	switch name {
	case "key":
		return nodeProp(n.Key)
	case "startWrapper":
		return nodeProp(n.StartWrapper)
	case "value":
		return nodeProp(n.Value)
	case "endWrapper":
		return nodeProp(n.EndWrapper)
	}
	return nil, false
}

func (n *CommentNode) Prop(name string) (any, bool) {
	switch name {
	case "open":
		return nodeProp(n.Open)
	case "value":
		return nodeProp(n.Value)
	case "close":
		return nodeProp(n.Close)
	}
	return nil, false
}

func (n *Doctype) Prop(name string) (any, bool) {
	switch name {
	case "attributes":
		nodes := make([]Node, len(n.Attributes))
		for i, a := range n.Attributes {
			nodes[i] = a
		}
		return nodes, true
	case "open":
		return nodeProp(n.Open)
	case "close":
		return nodeProp(n.Close)
	}
	return nil, false
}

func (n *DoctypeAttribute) Prop(name string) (any, bool) {
	switch name {
	case "startWrapper":
		return nodeProp(n.StartWrapper)
	case "value":
		return nodeProp(n.Value)
	case "endWrapper":
		return nodeProp(n.EndWrapper)
	}
	return nil, false
}

func (n *Simple) Prop(name string) (any, bool) {
	switch name {
	case "value":
		return n.Value, true
	case "templates":
		if n.HasTemplates {
			return []Node{}, true
		}
	}
	return nil, false
}

// Walk calls f for n and, when f returns true, for its descendants, in
// visitor key order (depth first, parents before children).
func Walk(n Node, f func(Node) bool) {
	if !f(n) {
		return
	}
	n.EachChild(func(c Node) { Walk(c, f) })
}
