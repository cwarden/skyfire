package js_parser

// This file holds the state that the ESTree parse mode records while the
// parser runs. The parser builds esbuild's AST as usual; in ESTree mode it
// also records the information that esbuild's AST does not keep, such as
// where each node ends, which expressions were parenthesized, and the
// TypeScript syntax that the normal parse skips. estree_convert.go turns the
// AST and this information into estree/ast nodes.

import (
	"sort"

	"github.com/octoberswimmer/skyfire/estree/ast"
	"github.com/octoberswimmer/skyfire/internal/js_ast"
	"github.com/octoberswimmer/skyfire/internal/logger"
)

// estRange is a range of byte offsets into the source.
type estRange struct {
	start int32
	end   int32
}

type estreeState struct {
	flavor ast.Flavor

	// Ranges of expressions without enclosing parentheses, and the range of
	// the outermost pair of parentheses around an expression.
	exprs  map[js_ast.E]estRange
	parens map[js_ast.E]estRange

	// Ranges recorded for a statement, innermost first. A statement such as
	// "export const x = 1" is recorded once for "const x = 1" and once more
	// with the "export" keyword.
	stmts map[js_ast.S][]estRange

	bindings map[js_ast.B]estRange

	// Expression statements that are part of a directive prologue
	directives map[*js_ast.SExpr]bool

	jsx map[*js_ast.EJSXElement]*estJSX

	// TypeScript information. Functions are keyed by the location of their
	// opening parenthesis, classes by the location of their body and
	// properties by their start location, because esbuild copies these
	// structures by value while parsing.
	fns       map[logger.Loc]*estFn
	classes   map[logger.Loc]*estClass
	props     map[logger.Loc]*estProp
	bindingTS map[js_ast.B]*estBinding
	exprTS    map[js_ast.E]*estBinding
	stmtTS    map[js_ast.S]*estStmt
	clauseTS  map[logger.Loc]*estClause
	arrows    map[*js_ast.EArrow]*estFn
	typeArgs  map[js_ast.E]ast.Node

	// Statements with modifier lists that TypeScript accepts and esbuild
	// does not
	soups []estSoup

	// script is set for the "script" and "commonjs" source types
	script bool

	// Rest parameters of the typescript-estree flavor, which may be followed
	// by other parameters
	restParams map[js_ast.B]bool

	// Start offsets of "yield" in the parameters of an arrow function inside
	// a generator. TypeScript parses such a "yield" as an identifier.
	yieldIdentifiers map[int32]bool

	// Type arguments parsed after an expression, waiting for the call,
	// "new" call or tagged template that follows
	pendingTypeArgs ast.Node

	// TypeScript enums and namespaces converted while parsing
	enums      map[*js_ast.SEnum]ast.Node
	namespaces map[*js_ast.SNamespace]ast.Node

	// Byte offset to UTF-16 offset table, nil when the source is ASCII
	utf16 []int32

	// Byte offsets of the start of each line
	lineStarts []int32
}

// estJSX holds the positions of the parts of a JSX element that esbuild's
// AST does not record.
type estJSX struct {
	openEnd    int32 // end of the ">" or "/>" of the opening tag
	closeStart int32 // start of the "<" of the closing tag
	closeEnd   int32 // end of the ">" of the closing tag
	children   []estRange
	attrs      []estJSXAttr
	typeArgs   ast.Node
}

type estJSXAttr struct {
	r          estRange
	valueRange estRange // the "{...}" around an expression value
}

// estFn holds TypeScript syntax of a function, method or arrow function.
type estFn struct {
	typeParams ast.Node
	returnType ast.Node
	thisParams []estThisParam // "this: T" parameters
	declare    bool
	start      int32 // start of "async" or "function", -1 when unknown
	end        int32 // end of a function without a body
}

type estClass struct {
	typeParams         ast.Node
	superTypeArguments ast.Node
	implements         []ast.Node
	abstract           bool
	declare            bool
}

// estThisParam is a "this" parameter and the number of other parameters
// before it. TypeScript accepts "this" in any position and reports a
// position other than the first in its checker.
type estThisParam struct {
	index int
	node  ast.Node
}

type estProp struct {
	start          int32 // start including decorators
	end            int32
	accessibility  string
	readonly       bool
	override       bool
	declare        bool
	abstract       bool
	optional       bool
	definite       bool
	isStatic       bool
	typeAnnotation ast.Node
	member         ast.Node // a TypeScript member that has no esbuild property, such as an index signature
}

// estBinding holds TypeScript syntax that belongs to a binding or to an
// expression that becomes a binding.
type estBinding struct {
	typeAnnotation ast.Node
	optional       bool
	definite       bool
	end            int32 // end including the type annotation
	accessibility  string
	readonly       bool
	override       bool
	paramProp      bool
	paramStart     int32
}

type estStmt struct {
	kind string // "type" for "import type" and "export type"
}

type estClause struct {
	kind string // "type" for "import { type x }"
}

func newESTreeState(flavor ast.Flavor) *estreeState {
	return &estreeState{
		flavor:     flavor,
		exprs:      make(map[js_ast.E]estRange),
		parens:     make(map[js_ast.E]estRange),
		stmts:      make(map[js_ast.S][]estRange),
		bindings:   make(map[js_ast.B]estRange),
		directives: make(map[*js_ast.SExpr]bool),
		jsx:        make(map[*js_ast.EJSXElement]*estJSX),
		fns:        make(map[logger.Loc]*estFn),
		classes:    make(map[logger.Loc]*estClass),
		props:      make(map[logger.Loc]*estProp),
		bindingTS:  make(map[js_ast.B]*estBinding),
		exprTS:     make(map[js_ast.E]*estBinding),
		stmtTS:     make(map[js_ast.S]*estStmt),
		clauseTS:   make(map[logger.Loc]*estClause),
		arrows:     make(map[*js_ast.EArrow]*estFn),
		typeArgs:   make(map[js_ast.E]ast.Node),
		enums:      make(map[*js_ast.SEnum]ast.Node),
		namespaces: make(map[*js_ast.SNamespace]ast.Node),
	}
}

// isZeroSizeExpr reports whether an expression type has no fields. All
// pointers to values of such a type may be equal, so these expressions
// cannot be keys of the maps above. Their ranges come from the token list.
func isZeroSizeExpr(e js_ast.E) bool {
	switch e.(type) {
	case *js_ast.EMissing, *js_ast.ENull, *js_ast.ESuper, *js_ast.EThis, *js_ast.EUndefined:
		return true
	}
	return false
}

// noteExpr records the range of an expression that was just parsed. The
// first range recorded for an expression is its own range. A later, wider
// range is the range of parentheses around it.
func (p *parser) estNoteExpr(expr js_ast.Expr, start int32, end int32) {
	if expr.Data == nil || isZeroSizeExpr(expr.Data) {
		return
	}
	r := estRange{start, end}
	if old, ok := p.est.exprs[expr.Data]; ok {
		if r != old && r.start <= old.start && r.end >= old.end {
			p.est.parens[expr.Data] = r
		}
		return
	}
	p.est.exprs[expr.Data] = r
}

// estOuterStart returns where an expression starts, including any
// parentheses around it.
func (p *parser) estOuterStart(expr js_ast.Expr) int32 {
	if r, ok := p.est.parens[expr.Data]; ok {
		return r.start
	}
	if r, ok := p.est.exprs[expr.Data]; ok {
		return r.start
	}
	return expr.Loc.Start
}

// estOuterEnd returns where an expression ends, including any parentheses
// around it.
func (p *parser) estOuterEnd(expr js_ast.Expr) int32 {
	if r, ok := p.est.parens[expr.Data]; ok {
		return r.end
	}
	if r, ok := p.est.exprs[expr.Data]; ok {
		return r.end
	}
	return p.estTokenEnd(expr.Loc.Start)
}

// estTokenEnd returns the end of the token that starts at pos.
func (p *parser) estTokenEnd(pos int32) int32 {
	tokens := p.lexer.Tokens
	i := sort.Search(len(tokens), func(i int) bool { return tokens[i].Start >= pos })
	if i < len(tokens) && tokens[i].Start == pos {
		return tokens[i].End
	}
	return pos
}

func (p *parser) estNoteStmt(stmt js_ast.Stmt, start int32, end int32) {
	if stmt.Data == nil {
		return
	}
	switch stmt.Data.(type) {
	case *js_ast.SEmpty, *js_ast.SDebugger, *js_ast.STypeScript:
		// These types have no fields or are shared, so their ranges come from
		// the token list
		return
	}
	r := estRange{start, end}
	list := p.est.stmts[stmt.Data]
	if len(list) > 0 && list[len(list)-1] == r {
		return
	}
	p.est.stmts[stmt.Data] = append(list, r)
}

func (p *parser) estNoteBinding(binding js_ast.Binding, start int32, end int32) {
	if binding.Data == nil || binding.Data == js_ast.BMissingShared {
		return
	}
	if _, ok := p.est.bindings[binding.Data]; !ok {
		p.est.bindings[binding.Data] = estRange{start, end}
	}
}

func (p *parser) estPrevEnd() int32 {
	return int32(p.lexer.PrevTokenEnd)
}

// estProp returns the TypeScript information for the property that starts
// at loc, creating it if needed.
func (p *parser) estPropAt(loc logger.Loc) *estProp {
	info := p.est.props[loc]
	if info == nil {
		info = &estProp{start: -1}
		p.est.props[loc] = info
	}
	return info
}

func (p *parser) estFnAt(loc logger.Loc) *estFn {
	info := p.est.fns[loc]
	if info == nil {
		info = &estFn{start: -1}
		p.est.fns[loc] = info
	}
	return info
}

func (p *parser) estClassAt(loc logger.Loc) *estClass {
	info := p.est.classes[loc]
	if info == nil {
		info = &estClass{}
		p.est.classes[loc] = info
	}
	return info
}

func (p *parser) estBindingTS(b js_ast.B) *estBinding {
	info := p.est.bindingTS[b]
	if info == nil {
		info = &estBinding{end: -1}
		p.est.bindingTS[b] = info
	}
	return info
}

func (p *parser) estExprTS(e js_ast.E) *estBinding {
	info := p.est.exprTS[e]
	if info == nil {
		info = &estBinding{end: -1}
		p.est.exprTS[e] = info
	}
	return info
}

func (p *parser) estStmtTS(s js_ast.S) *estStmt {
	info := p.est.stmtTS[s]
	if info == nil {
		info = &estStmt{}
		p.est.stmtTS[s] = info
	}
	return info
}

// estPrevTokenStart returns the start of the token before the current
// token, or -1.
func (p *parser) estPrevTokenStart() int32 {
	tokens := p.lexer.Tokens
	if len(tokens) < 2 {
		return -1
	}
	return tokens[len(tokens)-2].Start
}
