// Package ast defines the ESTree node types that the estree package
// produces.
//
// The node types and their properties follow the typescript-eslint AST
// specification (@typescript-eslint/types), which is a superset of the ESTree
// that espree produces: nodes such as Identifier carry TypeScript properties
// (Decorators, TypeAnnotation, Optional) that are empty for JavaScript. The
// Go field for an ESTree property has the property name with its first
// letter in upper case, and its JSON tag is the ESTree property name.
//
// Child properties have the type Node (nil when the ESTree value is null or
// absent) or []Node. Every node embeds Base, which holds the range, the
// line and column location and the parent of the node.
//
// Ranges are offsets in UTF-16 code units from the start of the source, as
// in JavaScript strings. Lines are 1-based and columns are 0-based UTF-16
// code unit offsets from the start of the line, as in ESLint.
//
// nodes_gen.go is generated from estree/internal/gen/spec.json; run
// "go generate ./estree/ast" after changing the generator.
package ast

//go:generate go run ../internal/gen

// Range holds the start and end offsets of a node in UTF-16 code units.
type Range [2]int

// Position is a line (1-based) and column (0-based, in UTF-16 code units).
type Position struct {
	Line   int `json:"line"`
	Column int `json:"column"`
}

// SourceLocation is the start and end position of a node, token or comment.
type SourceLocation struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

// Base holds the properties that all nodes share.
type Base struct {
	Range  Range          `json:"range"`
	Loc    SourceLocation `json:"loc"`
	Parent Node           `json:"-"`
}

// GetRange returns the range of the node.
func (b *Base) GetRange() Range { return b.Range }

// GetLoc returns the line and column location of the node.
func (b *Base) GetLoc() SourceLocation { return b.Loc }

// GetParent returns the parent of the node, or nil for the Program.
func (b *Base) GetParent() Node { return b.Parent }

func (b *Base) base() *Base { return b }

// Node is implemented by every ESTree node type in this package.
type Node interface {
	// Type returns the ESTree type name, such as "Identifier".
	Type() string
	GetRange() Range
	GetLoc() SourceLocation
	GetParent() Node
	// EachChild calls f for each child node, in visitor key order
	// (TSESTreeVisitorKeys). Null children are skipped.
	EachChild(f func(Node))
	// Prop returns the value of the ESTree property with the given name,
	// such as "operator". It reports false when the node type has no such
	// property. The type, range, loc and parent properties are not
	// available through Prop.
	Prop(name string) (any, bool)
	base() *Base
}

// RegExpInfo is the regex property of a regular expression Literal and of a
// RegularExpression token.
type RegExpInfo struct {
	Pattern string `json:"pattern"`
	Flags   string `json:"flags"`
}

// TemplateValue is the value property of a TemplateElement. Cooked is nil
// when the template is tagged and contains an invalid escape sequence.
type TemplateValue struct {
	Raw    string  `json:"raw"`
	Cooked *string `json:"cooked"`
}

// Token is an entry of Program.Tokens.
type Token struct {
	// Type is one of Boolean, Identifier, JSXIdentifier, JSXText, Keyword,
	// Null, Numeric, PrivateIdentifier, Punctuator, RegularExpression,
	// String or Template.
	Type  string
	Value string
	Range Range
	Loc   SourceLocation
	// Regex is set for RegularExpression tokens.
	Regex *RegExpInfo
}

// Comment is an entry of Program.Comments.
type Comment struct {
	// Type is "Line" for // comments and "Block" for /* */ comments. A
	// leading #! line has the type "Shebang".
	Type string
	// Value is the comment text without the delimiters.
	Value string
	Range Range
	Loc   SourceLocation
}

// Program is the root node.
type Program struct {
	Base
	Body []Node
	// SourceType is "module" or "script".
	SourceType string
	Tokens     []Token
	Comments   []Comment
}

// Type returns "Program".
func (n *Program) Type() string { return "Program" }

// EachChild calls f for each statement of the program.
func (n *Program) EachChild(f func(Node)) {
	for _, c := range n.Body {
		if c != nil {
			f(c)
		}
	}
}

// Prop returns the value of the named ESTree property.
func (n *Program) Prop(name string) (any, bool) {
	switch name {
	case "body":
		return n.Body, true
	case "sourceType":
		return n.SourceType, true
	case "tokens":
		return n.Tokens, true
	case "comments":
		return n.Comments, true
	}
	return nil, false
}

// Walk calls visit for node and then, if visit returns true, for its
// children in visitor key order, depth first. After the children of a node
// have been walked, leave is called for the node if it is not nil.
func Walk(node Node, visit func(Node) bool, leave func(Node)) {
	if node == nil {
		return
	}
	if visit(node) {
		node.EachChild(func(c Node) {
			Walk(c, visit, leave)
		})
	}
	if leave != nil {
		leave(node)
	}
}

// SetParents sets the Parent of every node below root to the node that
// contains it. The Parent of root is not changed.
func SetParents(root Node) {
	root.EachChild(func(c Node) {
		c.base().Parent = root
		SetParents(c)
	})
}

// NewNode returns a new zero node of the given ESTree type, or nil if the
// type is unknown.
func NewNode(typ string) Node {
	if typ == "Program" {
		return &Program{}
	}
	return newNode(typ)
}

// SetRange sets the range of a node.
func SetRange(n Node, r Range) {
	n.base().Range = r
}

// SetLoc sets the line and column location of a node.
func SetLoc(n Node, loc SourceLocation) {
	n.base().Loc = loc
}
