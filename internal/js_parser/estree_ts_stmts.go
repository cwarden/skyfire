package js_parser

// This file builds typescript-estree nodes for TypeScript statements that
// esbuild's parser discards or turns into JavaScript: interfaces, type
// aliases, enums, namespaces and modules, "declare" statements, function
// overloads and import assignments. Each builder returns an SESTree
// statement that holds the finished node.

import (
	"strings"

	"github.com/octoberswimmer/skyfire/estree/ast"
	iast "github.com/octoberswimmer/skyfire/internal/ast"
	"github.com/octoberswimmer/skyfire/internal/helpers"
	"github.com/octoberswimmer/skyfire/internal/js_ast"
	"github.com/octoberswimmer/skyfire/internal/js_lexer"
	"github.com/octoberswimmer/skyfire/internal/logger"
)

func (p *parser) estStmt(loc logger.Loc, node ast.Node, isExport bool) js_ast.Stmt {
	return js_ast.Stmt{Loc: loc, Data: &js_ast.SESTree{Node: node, IsExport: isExport}}
}

// estInterface parses an interface after the "interface" keyword.
func (p *parser) estInterface(start int32, opts parseStmtOpts) js_ast.Stmt {
	id := p.tsIdentifier()
	n := &ast.TSInterfaceDeclaration{ID: id, Extends: []ast.Node{}}
	n.TypeParameters = p.tsTypeParametersOpt(allowInOutVarianceAnnotations | allowEmptyTypeParameters)
	if p.lexer.Token == js_lexer.TExtends {
		p.lexer.Next()
		for {
			n.Extends = append(n.Extends, p.tsHeritage(false))
			if p.lexer.Token != js_lexer.TComma {
				break
			}
			p.lexer.Next()
		}
	}
	if p.lexer.IsContextualKeyword("implements") {
		// Not valid TypeScript, but esbuild accepts it
		p.lexer.Next()
		for {
			p.tsHeritage(false)
			if p.lexer.Token != js_lexer.TComma {
				break
			}
			p.lexer.Next()
		}
	}
	bodyStart := p.tsStart()
	members, end := p.tsObjectTypeMembers()
	n.Body = p.tsSet(&ast.TSInterfaceBody{Body: members}, bodyStart, end)
	return p.estStmt(logger.Loc{Start: start}, p.tsSet(n, start, end), opts.isExport)
}

// estTypeAlias parses a type alias after the "type" keyword.
func (p *parser) estTypeAlias(start int32, opts parseStmtOpts) js_ast.Stmt {
	id := p.tsIdentifier()
	n := &ast.TSTypeAliasDeclaration{ID: id}
	n.TypeParameters = p.tsTypeParametersOpt(allowInOutVarianceAnnotations | allowEmptyTypeParameters)
	p.lexer.Expect(js_lexer.TEquals)
	if p.lexer.IsContextualKeyword("intrinsic") {
		// "type Uppercase<S extends string> = intrinsic"
		r := p.lexer.Range()
		old := p.lexer
		p.lexer.Next()
		if p.lexer.Token != js_lexer.TDot {
			n.TypeAnnotation = p.tsSet(&ast.TSIntrinsicKeyword{}, r.Loc.Start, r.End())
		} else {
			p.lexer = old
		}
	}
	if n.TypeAnnotation == nil {
		n.TypeAnnotation = p.tsType(0)
	}
	p.lexer.ExpectOrInsertSemicolon()
	return p.estStmt(logger.Loc{Start: start}, p.tsSet(n, start, p.estPrevEnd()), opts.isExport)
}

// estTypeExport parses "export type { ... }", "export type { ... } from"
// and "export type * from" after "type". It returns false if the "type"
// starts a type alias.
func (p *parser) estTypeExport(loc logger.Loc, opts parseStmtOpts) (js_ast.Stmt, bool) {
	switch p.lexer.Token {
	case js_lexer.TOpenBrace:
		items, isSingleLine := p.parseExportClause()
		var stmt js_ast.Stmt
		if p.lexer.IsContextualKeyword("from") {
			p.lexer.Next()
			pathLoc, pathText, assertOrWith, flags := p.parsePath()
			importRecordIndex := p.addImportRecord(iast.ImportStmt, iast.EvaluationPhase, pathLoc, pathText, assertOrWith, flags)
			stmt = js_ast.Stmt{Loc: loc, Data: &js_ast.SExportFrom{Items: items, ImportRecordIndex: importRecordIndex, IsSingleLine: isSingleLine}}
		} else {
			stmt = js_ast.Stmt{Loc: loc, Data: &js_ast.SExportClause{Items: items, IsSingleLine: isSingleLine}}
		}
		p.lexer.ExpectOrInsertSemicolon()
		p.estStmtTS(stmt.Data).kind = "type"
		return stmt, true

	case js_lexer.TAsterisk:
		p.lexer.Next()
		star := &js_ast.SExportStar{}
		if p.lexer.IsContextualKeyword("as") {
			p.lexer.Next()
			name := p.parseClauseAlias("export")
			star.Alias = &js_ast.ExportStarAlias{Loc: p.lexer.Loc(), OriginalName: name.String}
			p.lexer.Next()
		}
		p.lexer.ExpectContextualKeyword("from")
		pathLoc, pathText, assertOrWith, flags := p.parsePath()
		star.ImportRecordIndex = p.addImportRecord(iast.ImportStmt, iast.EvaluationPhase, pathLoc, pathText, assertOrWith, flags)
		p.lexer.ExpectOrInsertSemicolon()
		stmt := js_ast.Stmt{Loc: loc, Data: star}
		p.estStmtTS(stmt.Data).kind = "type"
		return stmt, true
	}
	return js_ast.Stmt{}, false
}

// estEnum converts an enum that esbuild has parsed.
func (p *parser) estEnum(loc logger.Loc, opts parseStmtOpts, nameLoc logger.Loc, values []js_ast.EnumValue, bodyStart int32) js_ast.Stmt {
	c := p.estc
	n := &ast.TSEnumDeclaration{ID: c.identifier(nameLoc.Start)}
	n.Const = strings.HasPrefix(p.source.Contents[loc.Start:], "const")
	members := []ast.Node{}
	for _, v := range values {
		var id ast.Node
		if t, ok := c.tokenAt(v.Loc.Start); ok && t.Kind == js_lexer.TStringLiteral {
			id = c.stringLiteral(t.Start, t.End, helpers.UTF16ToString(v.Name))
		} else if ok && t.Kind == js_lexer.TPrivateIdentifier {
			id = c.set(&ast.PrivateIdentifier{Name: strings.TrimPrefix(helpers.UTF16ToString(v.Name), "#")}, t.Start, t.End)
		} else {
			id = c.identifier(v.Loc.Start)
		}
		m := &ast.TSEnumMember{ID: id}
		end := c.est.byteEnd(id)
		if v.ValueOrNil.Data != nil {
			m.Initializer = c.expr(v.ValueOrNil)
			end = c.outerRange(v.ValueOrNil).end
		}
		members = append(members, c.set(m, v.Loc.Start, end))
	}
	end := p.estPrevEnd()
	n.Body = c.set(&ast.TSEnumBody{Members: members}, bodyStart, end)
	return p.estStmt(loc, c.set(n, loc.Start, end), opts.isExport)
}

// estNamespace converts a namespace or module that esbuild has parsed.
// name is the Identifier, TSQualifiedName or string Literal after the
// keyword, and stmts are the statements of the body, or nil when there is
// no body.
func (p *parser) estNamespace(loc logger.Loc, opts parseStmtOpts, id ast.Node, stmts []js_ast.Stmt, hasBody bool, bodyStart int32) js_ast.Stmt {
	c := p.estc
	kind := "namespace"
	switch {
	case strings.HasPrefix(p.source.Contents[loc.Start:], "global"):
		kind = "global"
	case strings.HasPrefix(p.source.Contents[loc.Start:], "module"):
		kind = "module"
	}
	end := p.estPrevEnd()
	n := &ast.TSModuleDeclaration{ID: id, Kind: kind, Global: kind == "global"}
	// typescript-estree sets the directive property of the string literal
	// statements at the start of a module block, as it does for a program
	for _, stmt := range stmts {
		if _, ok := stmt.Data.(*js_ast.SComment); ok {
			continue
		}
		expr, ok := stmt.Data.(*js_ast.SExpr)
		if !ok {
			break
		}
		if str, ok := expr.Value.Data.(*js_ast.EString); !ok || str.PreferTemplate {
			break
		}
		if _, parenthesized := p.est.parens[expr.Value.Data]; parenthesized {
			break
		}
		p.est.directives[expr] = true
	}
	if hasBody {
		n.Body = c.set(&ast.TSModuleBlock{Body: c.stmts(stmts)}, bodyStart, end)
	}
	return p.estStmt(loc, c.set(n, loc.Start, end), opts.isExport)
}

// estNamespaceName parses the name of a namespace: "A" or "A.B.C".
func (p *parser) estNamespaceName() ast.Node {
	if p.lexer.Token == js_lexer.TStringLiteral {
		return p.tsLiteral()
	}
	return p.tsEntityName(false)
}

// estImportEquals converts "import x = require('y')" or "import x = a.b"
// after the "=".
func (p *parser) estImportEquals(loc logger.Loc, opts parseStmtOpts, nameLoc logger.Loc, isType bool) js_ast.Stmt {
	c := p.estc
	n := &ast.TSImportEqualsDeclaration{ID: c.identifier(nameLoc.Start), ImportKind: "value"}
	if isType {
		n.ImportKind = "type"
	}
	p.lexer.Expect(js_lexer.TEquals)
	if p.lexer.IsContextualKeyword("require") {
		old := p.lexer
		start := p.tsStart()
		p.lexer.Next()
		if p.lexer.Token == js_lexer.TOpenParen {
			p.lexer.Next()
			lit := p.tsLiteral()
			end := p.lexer.Range().End()
			p.lexer.Expect(js_lexer.TCloseParen)
			n.ModuleReference = c.set(&ast.TSExternalModuleReference{Expression: lit}, start, end)
		} else {
			p.lexer = old
		}
	}
	if n.ModuleReference == nil {
		n.ModuleReference = p.tsEntityName(false)
	}
	p.lexer.ExpectOrInsertSemicolon()
	return p.estStmt(loc, c.set(n, loc.Start, p.estPrevEnd()), opts.isExport)
}

// estNamespaceExport parses "export as namespace X;" after "namespace".
func (p *parser) estNamespaceExport(loc logger.Loc) js_ast.Stmt {
	id := p.tsIdentifier()
	p.lexer.ExpectOrInsertSemicolon()
	return p.estStmt(loc, p.tsSet(&ast.TSNamespaceExportDeclaration{ID: id}, loc.Start, p.estPrevEnd()), false)
}

// estDeclareStmt converts a statement that follows "declare" and starts the
// node at the "declare" keyword.
func (p *parser) estDeclareStmt(loc logger.Loc, stmt js_ast.Stmt, opts parseStmtOpts) js_ast.Stmt {
	c := p.estc
	var node ast.Node
	switch s := stmt.Data.(type) {
	case *js_ast.SESTree:
		node, _ = s.Node.(ast.Node)
	case *js_ast.SLocal:
		node = c.varDecl(stmt, s)
	case *js_ast.SFunction:
		node = c.fnDecl(stmt, s)
	case *js_ast.SClass:
		node = c.classDecl(stmt, s)
	}
	if node == nil {
		return stmt
	}
	switch n := node.(type) {
	case *ast.VariableDeclaration:
		n.Declare = true
	case *ast.TSDeclareFunction:
		n.Declare = true
	case *ast.ClassDeclaration:
		n.Declare = true
	case *ast.TSEnumDeclaration:
		n.Declare = true
	case *ast.TSModuleDeclaration:
		n.Declare = true
	case *ast.TSInterfaceDeclaration:
		n.Declare = true
	case *ast.TSTypeAliasDeclaration:
		n.Declare = true
	}
	c.set(node, loc.Start, c.est.byteEnd(node))
	return p.estStmt(loc, node, opts.isExport)
}

// estBodilessFunction converts a function declaration without a body,
// which is an overload signature or a "declare function".
func (p *parser) estBodilessFunction(start int32, fn js_ast.Fn, opts parseStmtOpts) js_ast.Stmt {
	c := p.estc
	n := c.function(&fn, true)
	return p.estStmt(logger.Loc{Start: start}, c.set(n, start, p.estPrevEnd()), opts.isExport)
}

// estDeclareClass converts a class in a "declare" context. Its declare
// property is set by estDeclareStmt when the "declare" keyword is present.
func (p *parser) estDeclareClass(loc logger.Loc, class js_ast.Class, opts parseStmtOpts) js_ast.Stmt {
	c := p.estc
	n := &ast.ClassDeclaration{}
	c.class(&class, &n.ID, &n.SuperClass, &n.Body, &n.Decorators, &n.TypeParameters, &n.SuperTypeArguments, &n.Implements, &n.Abstract, &n.Declare)
	n.Declare = false
	return p.estStmt(loc, c.set(n, loc.Start, p.estPrevEnd()), opts.isExport)
}

// estParseNamespace parses "namespace A.B { ... }", "module A { ... }" or
// "declare module 'x' { ... }" after the keyword.
func (p *parser) estParseNamespace(loc logger.Loc, opts parseStmtOpts) js_ast.Stmt {
	id := p.estNamespaceName()
	p.pushScopeForParsePass(js_ast.ScopeEntry, loc)
	p.currentScope.TSNamespace = &js_ast.TSNamespaceScope{
		ExportedMembers: make(js_ast.TSNamespaceMembers),
		ArgRef:          iast.InvalidRef,
	}
	oldFnOrArrowData := p.fnOrArrowDataParse
	p.fnOrArrowDataParse = fnOrArrowDataParse{
		isThisDisallowed:   true,
		isReturnDisallowed: true,
		needsAsyncLoc:      logger.Loc{Start: -1},
	}
	var stmts []js_ast.Stmt
	hasBody := false
	bodyStart := p.lexer.Loc().Start
	if opts.isTypeScriptDeclare && p.lexer.Token != js_lexer.TOpenBrace {
		p.lexer.ExpectOrInsertSemicolon()
	} else {
		hasBody = true
		p.lexer.Expect(js_lexer.TOpenBrace)
		stmts = p.parseStmtsUpTo(js_lexer.TCloseBrace, parseStmtOpts{
			isNamespaceScope:    true,
			isTypeScriptDeclare: opts.isTypeScriptDeclare,
		})
		p.lexer.Next()
	}
	p.fnOrArrowDataParse = oldFnOrArrowData
	p.popScope()
	return p.estNamespace(loc, opts, id, stmts, hasBody, bodyStart)
}

// estIsBodilessMethod reports whether a class property is a method without
// a body, such as an overload signature.
func estIsBodilessMethod(prop js_ast.Property) bool {
	if fn, ok := prop.ValueOrNil.Data.(*js_ast.EFunction); ok {
		return fn.Fn.Body.Loc.Start == 0 && fn.Fn.Body.Block.CloseBraceLoc.Start == 0
	}
	return false
}

type estModifier struct {
	word  string
	start int32
}

// estSoup records a statement whose modifiers TypeScript accepts and
// esbuild does not, so that its ranges can be set the way typescript-estree
// sets them: an export declaration starts at the first "export" and its
// declaration at the modifier after that "export".
type estSoup struct {
	start     int32
	declStart int32
	// exportStart is the start of the export statement that follows the
	// modifiers, as in "export export * from 'x'", or -1
	exportStart int32
}

// estModifierRun scans the modifiers at the start of a statement without
// consuming them. TypeScript reads "export", "declare", "abstract" and
// "async" in any number and order before a declaration. stmtExport is set
// when the run is followed by an "export" that starts an export statement
// of its own, such as "export * from".
func (p *parser) estModifierRun() (run []estModifier, stmtExport bool) {
	old := p.lexer
	defer func() { p.lexer = old }()
	for {
		start := p.lexer.Loc().Start
		switch {
		case p.lexer.Token == js_lexer.TExport:
			p.lexer.Next()
			if p.lexer.Token == js_lexer.TDefault {
				// "default" is a modifier before a class or function declaration
				defaultStart := p.lexer.Loc().Start
				defaultLexer := p.lexer
				p.lexer.Next()
				isModifier := p.lexer.Token == js_lexer.TClass || p.lexer.Token == js_lexer.TFunction ||
					p.lexer.IsContextualKeyword("abstract") || p.lexer.IsContextualKeyword("async")
				p.lexer = defaultLexer
				if !isModifier {
					return run, true
				}
				run = append(run, estModifier{"export", start}, estModifier{"default", defaultStart})
				p.lexer.Next()
				continue
			}
			switch p.lexer.Token {
			case js_lexer.TAsterisk, js_lexer.TOpenBrace, js_lexer.TEquals:
				return run, true
			}
			if p.lexer.IsContextualKeyword("as") {
				return run, true
			}
			if p.lexer.IsContextualKeyword("type") {
				typeLexer := p.lexer
				p.lexer.Next()
				isStmt := p.lexer.Token == js_lexer.TOpenBrace || p.lexer.Token == js_lexer.TAsterisk
				p.lexer = typeLexer
				if isStmt {
					return run, true
				}
			}
			run = append(run, estModifier{"export", start})

		case p.lexer.Token == js_lexer.TIdentifier && (p.lexer.Raw() == "declare" || p.lexer.Raw() == "abstract" || p.lexer.Raw() == "async"):
			word := p.lexer.Raw()
			p.lexer.Next()
			if p.lexer.HasNewlineBefore {
				return run, false
			}
			switch p.lexer.Token {
			case js_lexer.TClass, js_lexer.TFunction, js_lexer.TConst, js_lexer.TVar, js_lexer.TEnum, js_lexer.TExport, js_lexer.TImport, js_lexer.TIdentifier:
			default:
				return run, false
			}
			run = append(run, estModifier{word, start})

		default:
			return run, false
		}
	}
}

// estModifierSoup parses a statement with a modifier list that esbuild does
// not accept and TypeScript does: a repeated modifier, an "export" after
// another modifier, or modifiers before an export statement. It reports
// false, without consuming anything, for other statements and for modifier
// lists it does not handle.
func (p *parser) estModifierSoup(loc logger.Loc, opts parseStmtOpts) (js_ast.Stmt, bool) {
	run, stmtExport := p.estModifierRun()
	if len(run) == 0 {
		return js_ast.Stmt{}, false
	}
	seen := make(map[string]bool)
	isSoup := stmtExport
	var anyDeclare, anyAbstract, anyAsync, anyDefault bool
	for i, m := range run {
		if seen[m.word] || (m.word == "export" && i > 0) {
			isSoup = true
		}
		seen[m.word] = true
		switch m.word {
		case "declare":
			anyDeclare = true
		case "abstract":
			anyAbstract = true
		case "async":
			anyAsync = true
		case "default":
			anyDefault = true
		}
	}
	if !isSoup {
		return js_ast.Stmt{}, false
	}
	firstExport := run[0].word == "export"
	if stmtExport && (anyDeclare || anyAbstract || anyAsync || anyDefault) {
		return js_ast.Stmt{}, false
	}

	// Check what follows the modifiers before consuming them
	old := p.lexer
	for range run {
		p.lexer.Next()
	}
	next := p.lexer.Token
	if (anyAbstract && next != js_lexer.TClass) || (anyAsync && next != js_lexer.TFunction) ||
		(anyDefault && next != js_lexer.TClass && next != js_lexer.TFunction) {
		p.lexer = old
		return js_ast.Stmt{}, false
	}

	declStart := loc.Start
	if firstExport {
		if len(run) > 1 {
			declStart = run[1].start
		} else {
			declStart = p.lexer.Loc().Start
		}
		if !opts.isModuleScope && !opts.isNamespaceScope {
			opts.isModuleScope = true
		}
	}
	soup := estSoup{start: loc.Start, declStart: declStart, exportStart: -1}
	if stmtExport {
		soup.exportStart = p.lexer.Loc().Start
	}
	p.est.soups = append(p.est.soups, soup)

	if stmtExport {
		// "export export * from 'x'" is the export statement that starts at
		// the last "export", with the range of the whole statement
		return p.parseStmt(opts), true
	}

	opts.isExport = firstExport || opts.isExport
	// With "default" among the modifiers, typescript-estree makes a named
	// export of a declaration without a name
	opts.isNameOptional = opts.isNameOptional || anyDefault
	if anyDeclare {
		opts.isTypeScriptDeclare = true
		opts.lexicalDecl = lexicalDeclAllowAll
	}
	var stmt js_ast.Stmt
	switch next {
	case js_lexer.TClass:
		opts.isTSAbstractClass = anyAbstract
		stmt = p.parseClassStmt(loc, opts)
	case js_lexer.TFunction:
		p.lexer.Next()
		stmt = p.parseFnStmt(loc, opts, anyAsync, logger.Range{Loc: loc, Len: 5})
	default:
		stmt = p.parseStmt(opts)
	}
	if anyDeclare {
		stmt = p.estDeclareStmt(loc, stmt, opts)
	}
	return stmt, true
}

// estFixSoupRanges sets the ranges of the statements that estModifierSoup
// parsed the way typescript-estree sets them.
func (p *parser) estFixSoupRanges(program *ast.Program) {
	if len(p.est.soups) == 0 {
		return
	}
	c := p.estc
	ast.Walk(program, func(n ast.Node) bool {
		var decl ast.Node
		switch e := n.(type) {
		case *ast.ExportNamedDeclaration:
			decl = e.Declaration
		case *ast.ExportDefaultDeclaration:
			decl = e.Declaration
		case *ast.ExportAllDeclaration:
		default:
			return true
		}
		start, end := p.est.byteStart(n), p.est.byteEnd(n)
		for _, soup := range p.est.soups {
			if soup.exportStart >= 0 {
				// An export statement after modifiers starts at the first
				// modifier and keeps its declaration's range
				if start == soup.exportStart {
					c.set(n, soup.start, end)
					break
				}
				continue
			}
			if start != soup.start && start != soup.declStart {
				continue
			}
			c.set(n, soup.start, end)
			if decl != nil && soup.declStart != soup.start {
				c.set(decl, soup.declStart, p.est.byteEnd(decl))
			}
			break
		}
		return true
	}, nil)
}
