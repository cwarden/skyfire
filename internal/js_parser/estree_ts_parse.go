package js_parser

// This file parses TypeScript type syntax into typescript-estree nodes. It
// is used in the ESTree parse mode at the places where ts_parser.go skips
// over types. It follows the structure of the TypeScript compiler's type
// parser (parseType, parseUnionTypeOrHigher, parseNonArrayType and so on)
// and uses esbuild's lexer, so it accepts the same tokens as the skip
// functions in ts_parser.go.

import (
	"github.com/octoberswimmer/skyfire/estree/ast"
	"github.com/octoberswimmer/skyfire/internal/helpers"
	"github.com/octoberswimmer/skyfire/internal/js_ast"
	"github.com/octoberswimmer/skyfire/internal/js_lexer"
	"github.com/octoberswimmer/skyfire/internal/logger"
)

type tsParseFlags uint8

const (
	tsDisallowConditional tsParseFlags = 1 << iota
	tsInReturnType
)

func (p *parser) tsSet(n ast.Node, start int32, end int32) ast.Node {
	return p.estc.set(n, start, end)
}

func (p *parser) tsStart() int32 {
	return p.lexer.Loc().Start
}

// tsIdentifier converts the current identifier or keyword token to an
// Identifier and moves past it.
func (p *parser) tsIdentifier() *ast.Identifier {
	r := p.lexer.Range()
	name := p.lexer.Identifier.String
	if p.lexer.Token != js_lexer.TIdentifier {
		name = p.lexer.Raw()
		if !p.lexer.IsIdentifierOrKeyword() {
			p.lexer.Expect(js_lexer.TIdentifier)
		}
	}
	p.lexer.Next()
	n := &ast.Identifier{Name: name}
	p.tsSet(n, r.Loc.Start, r.End())
	return n
}

func (p *parser) tsTypeAnnotationFrom(start int32, typ ast.Node) ast.Node {
	n := &ast.TSTypeAnnotation{TypeAnnotation: typ}
	return p.tsSet(n, start, p.estPrevEnd())
}

// tsTypeAnnotation parses ": Type". The current token is the colon.
func (p *parser) tsTypeAnnotation() ast.Node {
	start := p.tsStart()
	p.lexer.Expect(js_lexer.TColon)
	return p.tsTypeAnnotationFrom(start, p.tsType(0))
}

// tsReturnTypeAnnotation parses ": Type" or "=> Type" in a return type
// position, where a type predicate is allowed.
func (p *parser) tsReturnTypeAnnotation() ast.Node {
	start := p.tsStart()
	p.lexer.Next()
	return p.tsTypeAnnotationFrom(start, p.tsReturnType())
}

// tsReturnType parses a type that may be a type predicate.
func (p *parser) tsReturnType() ast.Node {
	start := p.tsStart()

	// "asserts x", "asserts x is T", "asserts this"
	if p.lexer.IsContextualKeyword("asserts") {
		old := p.lexer
		p.lexer.Next()
		if !p.lexer.HasNewlineBefore && (p.lexer.Token == js_lexer.TIdentifier || p.lexer.Token == js_lexer.TThis) {
			name := p.tsPredicateName()
			n := &ast.TSTypePredicate{Asserts: true, ParameterName: name}
			end := p.est.byteEnd(name)
			if p.lexer.IsContextualKeyword("is") && !p.lexer.HasNewlineBefore {
				p.lexer.Next()
				typ := p.tsType(0)
				n.TypeAnnotation = p.tsSet(&ast.TSTypeAnnotation{TypeAnnotation: typ}, p.est.byteStart(typ), p.est.byteEnd(typ))
				end = p.estPrevEnd()
			}
			return p.tsSet(n, start, end)
		}
		p.lexer = old
	}

	// "x is T", "this is T"
	if p.lexer.Token == js_lexer.TIdentifier || p.lexer.Token == js_lexer.TThis {
		old := p.lexer
		p.lexer.Next()
		isPredicate := p.lexer.IsContextualKeyword("is") && !p.lexer.HasNewlineBefore
		p.lexer = old
		if isPredicate {
			name := p.tsPredicateName()
			p.lexer.Next() // "is"
			typ := p.tsType(0)
			ta := p.tsSet(&ast.TSTypeAnnotation{TypeAnnotation: typ}, p.est.byteStart(typ), p.est.byteEnd(typ))
			n := &ast.TSTypePredicate{ParameterName: name, TypeAnnotation: ta}
			return p.tsSet(n, start, p.estPrevEnd())
		}
	}
	return p.tsType(0)
}

func (p *parser) tsPredicateName() ast.Node {
	if p.lexer.Token == js_lexer.TThis {
		r := p.lexer.Range()
		p.lexer.Next()
		return p.tsSet(&ast.TSThisType{}, r.Loc.Start, r.End())
	}
	return p.tsIdentifier()
}

// tsType parses a type, including conditional types and function types.
func (p *parser) tsType(flags tsParseFlags) ast.Node {
	start := p.tsStart()
	if p.tsIsStartOfFunctionType() {
		return p.tsFunctionOrConstructorType()
	}
	typ := p.tsUnionType(flags)
	if flags&tsDisallowConditional == 0 && p.lexer.Token == js_lexer.TExtends && !p.lexer.HasNewlineBefore {
		p.lexer.Next()
		extendsType := p.tsType(tsDisallowConditional)
		p.lexer.Expect(js_lexer.TQuestion)
		trueType := p.tsType(0)
		p.lexer.Expect(js_lexer.TColon)
		falseType := p.tsType(0)
		n := &ast.TSConditionalType{CheckType: typ, ExtendsType: extendsType, TrueType: trueType, FalseType: falseType}
		return p.tsSet(n, start, p.estPrevEnd())
	}
	return typ
}

// tsIsStartOfFunctionType reports whether the current token starts a
// function type such as "(a: T) => U", "<T>() => U", "new () => T" or
// "abstract new () => T".
func (p *parser) tsIsStartOfFunctionType() bool {
	switch p.lexer.Token {
	case js_lexer.TLessThan, js_lexer.TNew:
		return true
	case js_lexer.TOpenParen:
		old := p.lexer
		p.lexer.IsLogDisabled = true
		result := p.tsIsUnambiguouslyStartOfFunctionType()
		p.lexer = old
		return result
	case js_lexer.TIdentifier:
		if p.lexer.IsContextualKeyword("abstract") {
			old := p.lexer
			p.lexer.Next()
			result := p.lexer.Token == js_lexer.TNew
			p.lexer = old
			return result
		}
	}
	return false
}

// tsIsUnambiguouslyStartOfFunctionType implements the TypeScript function
// of the same name. The current token is "(". It may move the lexer.
func (p *parser) tsIsUnambiguouslyStartOfFunctionType() (result bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(js_lexer.LexerPanic); !ok {
				panic(r)
			}
			result = false
		}
	}()
	p.lexer.Next()
	if p.lexer.Token == js_lexer.TCloseParen || p.lexer.Token == js_lexer.TDotDotDot {
		return true
	}
	if p.tsSkipParameterStart() {
		switch p.lexer.Token {
		case js_lexer.TColon, js_lexer.TComma, js_lexer.TQuestion, js_lexer.TEquals:
			return true
		case js_lexer.TCloseParen:
			p.lexer.Next()
			if p.lexer.Token == js_lexer.TEqualsGreaterThan {
				return true
			}
		}
	}
	return false
}

func (p *parser) tsSkipParameterStart() bool {
	switch p.lexer.Token {
	case js_lexer.TIdentifier, js_lexer.TThis:
		p.lexer.Next()
		return true
	case js_lexer.TOpenBracket, js_lexer.TOpenBrace:
		old := p.lexer
		ok := func() (ok bool) {
			defer func() {
				if r := recover(); r != nil {
					if _, isLexerPanic := r.(js_lexer.LexerPanic); !isLexerPanic {
						panic(r)
					}
					ok = false
				}
			}()
			p.skipTypeScriptBinding()
			return true
		}()
		if !ok {
			p.lexer = old
		}
		return ok
	}
	if p.lexer.IsIdentifierOrKeyword() {
		p.lexer.Next()
		return true
	}
	return false
}

func (p *parser) tsFunctionOrConstructorType() ast.Node {
	start := p.tsStart()
	isAbstract := false
	if p.lexer.IsContextualKeyword("abstract") {
		isAbstract = true
		p.lexer.Next()
	}
	isConstructor := false
	if p.lexer.Token == js_lexer.TNew {
		isConstructor = true
		p.lexer.Next()
	}
	typeParams := p.tsTypeParametersOpt(allowConstModifier)
	params := p.tsParams()
	returnStart := p.tsStart()
	p.lexer.Expect(js_lexer.TEqualsGreaterThan)
	returnType := p.tsTypeAnnotationFrom(returnStart, p.tsReturnType())
	end := p.est.byteEnd(returnType)
	if isConstructor {
		n := &ast.TSConstructorType{Abstract: isAbstract, TypeParameters: typeParams, Params: params, ReturnType: returnType}
		return p.tsSet(n, start, end)
	}
	n := &ast.TSFunctionType{TypeParameters: typeParams, Params: params, ReturnType: returnType}
	return p.tsSet(n, start, end)
}

func (p *parser) tsUnionType(flags tsParseFlags) ast.Node {
	return p.tsUnionOrIntersection(js_lexer.TBar, flags)
}

func (p *parser) tsUnionOrIntersection(op js_lexer.T, flags tsParseFlags) ast.Node {
	start := p.tsStart()
	hasLeadingOperator := false
	if p.lexer.Token == op {
		hasLeadingOperator = true
		p.lexer.Next()
	}
	constituent := func() ast.Node {
		if p.tsIsStartOfFunctionType() {
			return p.tsFunctionOrConstructorType()
		}
		if op == js_lexer.TBar {
			return p.tsUnionOrIntersection(js_lexer.TAmpersand, flags)
		}
		return p.tsTypeOperator(flags)
	}
	typ := constituent()
	if p.lexer.Token == op || hasLeadingOperator {
		types := []ast.Node{typ}
		for p.lexer.Token == op {
			p.lexer.Next()
			types = append(types, constituent())
		}
		end := p.estPrevEnd()
		if op == js_lexer.TBar {
			return p.tsSet(&ast.TSUnionType{Types: types}, start, end)
		}
		return p.tsSet(&ast.TSIntersectionType{Types: types}, start, end)
	}
	return typ
}

func (p *parser) tsTypeOperator(flags tsParseFlags) ast.Node {
	start := p.tsStart()
	if p.lexer.Token == js_lexer.TIdentifier {
		switch p.lexer.Raw() {
		case "keyof", "unique", "readonly":
			op := p.lexer.Raw()
			old := p.lexer
			p.lexer.Next()
			// "keyof" may also be a type name, as in "[keyof: T]"
			if p.tsCanStartType() {
				typ := p.tsTypeOperator(flags)
				n := &ast.TSTypeOperator{Operator: op, TypeAnnotation: typ}
				return p.tsSet(n, start, p.estPrevEnd())
			}
			p.lexer = old

		case "infer":
			old := p.lexer
			p.lexer.Next()
			if p.lexer.Token == js_lexer.TIdentifier || p.lexer.IsIdentifierOrKeyword() {
				nameStart := p.tsStart()
				name := p.tsIdentifier()
				param := &ast.TSTypeParameter{Name: name}
				end := p.est.byteEnd(name)
				if p.lexer.Token == js_lexer.TExtends {
					if constraint := p.tsTryInferConstraint(flags); constraint != nil {
						param.Constraint = constraint
						end = p.estPrevEnd()
					}
				}
				p.tsSet(param, nameStart, end)
				n := &ast.TSInferType{TypeParameter: param}
				return p.tsSet(n, start, end)
			}
			p.lexer = old
		}
	}
	return p.tsPostfixType()
}

// tsTryInferConstraint parses "extends C" after "infer X". The constraint
// is not taken when it is followed by "?" outside a context that
// disallows conditional types, because then the "extends" starts a
// conditional type.
func (p *parser) tsTryInferConstraint(flags tsParseFlags) (result ast.Node) {
	old := p.lexer
	p.lexer.IsLogDisabled = true
	defer func() {
		r := recover()
		if _, isLexerPanic := r.(js_lexer.LexerPanic); isLexerPanic {
			p.lexer = old
			result = nil
		} else if r != nil {
			panic(r)
		}
	}()
	p.lexer.Expect(js_lexer.TExtends)
	constraint := p.tsType(tsDisallowConditional)
	if flags&tsDisallowConditional == 0 && p.lexer.Token == js_lexer.TQuestion {
		p.lexer.Unexpected()
	}
	p.lexer.IsLogDisabled = old.IsLogDisabled
	return constraint
}

func (p *parser) tsCanStartType() bool {
	switch p.lexer.Token {
	case js_lexer.TColon, js_lexer.TComma, js_lexer.TCloseBracket, js_lexer.TCloseParen, js_lexer.TCloseBrace,
		js_lexer.TEquals, js_lexer.TSemicolon, js_lexer.TGreaterThan, js_lexer.TQuestion, js_lexer.TIn, js_lexer.TEndOfFile,
		js_lexer.TBar, js_lexer.TAmpersand:
		return false
	}
	return true
}

func (p *parser) tsPostfixType() ast.Node {
	start := p.tsStart()
	// TypeScript's node for the type starts after the previous token
	fullStart := p.estPrevEnd()
	typ := p.tsNonArrayType()
	for !p.lexer.HasNewlineBefore {
		switch p.lexer.Token {
		case js_lexer.TExclamation:
			// A postfix JSDoc non-nullable type such as "T!"
			innerEnd := p.estPrevEnd()
			end := p.lexer.Range().End()
			p.lexer.Next()
			n := &ast.TSJSDocNonNullableType{TypeAnnotation: p.tsJSDocTypeAnnotation(fullStart, typ, innerEnd), Postfix: true}
			typ = p.tsSet(n, start, end)
			continue
		case js_lexer.TQuestion:
			// A postfix JSDoc nullable type such as "T?", unless the "?" starts
			// the branches of a conditional type or expression
			if p.tsNextTokenIsStartOfType() {
				return typ
			}
			innerEnd := p.estPrevEnd()
			end := p.lexer.Range().End()
			p.lexer.Next()
			n := &ast.TSJSDocNullableType{TypeAnnotation: p.tsJSDocTypeAnnotation(fullStart, typ, innerEnd), Postfix: true}
			typ = p.tsSet(n, start, end)
			continue
		case js_lexer.TOpenBracket:
			p.lexer.Next()
			if p.lexer.Token == js_lexer.TCloseBracket {
				end := p.lexer.Range().End()
				p.lexer.Next()
				typ = p.tsSet(&ast.TSArrayType{ElementType: typ}, start, end)
				continue
			}
			index := p.tsType(0)
			end := p.lexer.Range().End()
			p.lexer.Expect(js_lexer.TCloseBracket)
			typ = p.tsSet(&ast.TSIndexedAccessType{ObjectType: typ, IndexType: index}, start, end)
			continue
		}
		break
	}
	return typ
}

var tsKeywordTypes = map[string]func() ast.Node{
	"any":       func() ast.Node { return &ast.TSAnyKeyword{} },
	"unknown":   func() ast.Node { return &ast.TSUnknownKeyword{} },
	"number":    func() ast.Node { return &ast.TSNumberKeyword{} },
	"bigint":    func() ast.Node { return &ast.TSBigIntKeyword{} },
	"boolean":   func() ast.Node { return &ast.TSBooleanKeyword{} },
	"string":    func() ast.Node { return &ast.TSStringKeyword{} },
	"symbol":    func() ast.Node { return &ast.TSSymbolKeyword{} },
	"object":    func() ast.Node { return &ast.TSObjectKeyword{} },
	"never":     func() ast.Node { return &ast.TSNeverKeyword{} },
	"undefined": func() ast.Node { return &ast.TSUndefinedKeyword{} },
	"intrinsic": func() ast.Node { return &ast.TSIntrinsicKeyword{} },
}

// tsJSDocTypeAnnotation wraps the type of a JSDoc nullable or non-nullable
// type in a TSTypeAnnotation the way typescript-estree's
// convertTypeAnnotation does: the range starts one before the start of the
// TypeScript node of the type, which includes the trivia after the previous
// token, and ends at the end of that node, which includes parentheses.
func (p *parser) tsJSDocTypeAnnotation(fullStart int32, typ ast.Node, end int32) ast.Node {
	return p.tsSet(&ast.TSTypeAnnotation{TypeAnnotation: typ}, fullStart-1, end)
}

// tsJSDocUnknownOrNullable parses the rest of a prefix "?" type, which
// spans qStart to qEnd: "?" alone before ",", "}", ")", ">", "=" or "|" is
// a JSDoc unknown type, and "?" followed by a type is a JSDoc nullable type.
func (p *parser) tsJSDocUnknownOrNullable(qStart int32, qEnd int32) ast.Node {
	switch p.lexer.Token {
	case js_lexer.TComma, js_lexer.TCloseBrace, js_lexer.TCloseParen, js_lexer.TGreaterThan, js_lexer.TEquals, js_lexer.TBar:
		return p.tsSet(&ast.TSJSDocUnknownType{}, qStart, qEnd)
	}
	typ := p.tsType(0)
	end := p.estPrevEnd()
	n := &ast.TSJSDocNullableType{TypeAnnotation: p.tsJSDocTypeAnnotation(qEnd, typ, end)}
	return p.tsSet(n, qStart, end)
}

// tsNextTokenIsStartOfType reports whether the token after the current one
// can start a type, as TypeScript's isStartOfType decides it.
func (p *parser) tsNextTokenIsStartOfType() bool {
	old := p.lexer
	defer func() { p.lexer = old }()
	p.lexer.Next()
	switch p.lexer.Token {
	case js_lexer.TIdentifier, js_lexer.TVoid, js_lexer.TNull, js_lexer.TThis, js_lexer.TTypeof, js_lexer.TNew,
		js_lexer.TOpenBrace, js_lexer.TOpenBracket, js_lexer.TLessThan, js_lexer.TBar, js_lexer.TAmpersand,
		js_lexer.TStringLiteral, js_lexer.TNumericLiteral, js_lexer.TBigIntegerLiteral, js_lexer.TTrue, js_lexer.TFalse,
		js_lexer.TAsterisk, js_lexer.TQuestion, js_lexer.TExclamation, js_lexer.TDotDotDot, js_lexer.TImport,
		js_lexer.TNoSubstitutionTemplateLiteral, js_lexer.TTemplateHead, js_lexer.TFunction, js_lexer.TOpenParen:
		return true
	case js_lexer.TMinus:
		p.lexer.Next()
		return p.lexer.Token == js_lexer.TNumericLiteral || p.lexer.Token == js_lexer.TBigIntegerLiteral
	}
	return false
}

func (p *parser) tsNonArrayType() ast.Node {
	start := p.tsStart()
	r := p.lexer.Range()
	switch p.lexer.Token {
	case js_lexer.TAsterisk:
		// A JSDoc "all" type
		p.lexer.Next()
		return p.tsSet(&ast.TSJSDocAllType{}, r.Loc.Start, r.End())

	case js_lexer.TAsteriskEquals:
		// "*" before "=", as in "let x: *= 1"
		p.lexer.SplitAsteriskEquals()
		return p.tsSet(&ast.TSJSDocAllType{}, r.Loc.Start, r.Loc.Start+1)

	case js_lexer.TQuestion:
		p.lexer.Next()
		return p.tsJSDocUnknownOrNullable(r.Loc.Start, r.End())

	case js_lexer.TQuestionQuestion:
		// TypeScript reads "??" as two prefix "?" tokens, of which
		// typescript-estree's token list has only the second
		p.lexer.Next()
		if n := len(p.lexer.Tokens); n >= 2 && p.lexer.Tokens[n-2].Start == r.Loc.Start {
			p.lexer.Tokens[n-2].Start++
			p.lexer.Tokens[n-2].Kind = js_lexer.TQuestion
		}
		inner := p.tsJSDocUnknownOrNullable(r.Loc.Start+1, r.End())
		end := p.estPrevEnd()
		n := &ast.TSJSDocNullableType{TypeAnnotation: p.tsJSDocTypeAnnotation(r.Loc.Start+1, inner, end)}
		return p.tsSet(n, r.Loc.Start, end)

	case js_lexer.TExclamation:
		// A prefix JSDoc non-nullable type, which applies to a type without
		// array suffixes
		p.lexer.Next()
		typ := p.tsNonArrayType()
		end := p.estPrevEnd()
		n := &ast.TSJSDocNonNullableType{TypeAnnotation: p.tsJSDocTypeAnnotation(r.End(), typ, end)}
		return p.tsSet(n, r.Loc.Start, end)

	case js_lexer.TIdentifier:
		if make, ok := tsKeywordTypes[p.lexer.Raw()]; ok && p.lexer.Raw() != "intrinsic" {
			old := p.lexer
			p.lexer.Next()
			if p.lexer.Token != js_lexer.TDot {
				return p.tsSet(make(), r.Loc.Start, r.End())
			}
			p.lexer = old
		}
		if p.lexer.IsContextualKeyword("asserts") {
			old := p.lexer
			p.lexer.Next()
			if !p.lexer.HasNewlineBefore && (p.lexer.Token == js_lexer.TIdentifier || p.lexer.Token == js_lexer.TThis) {
				p.lexer = old
				return p.tsReturnType()
			}
			p.lexer = old
		}
		return p.tsTypeReference()

	case js_lexer.TVoid:
		p.lexer.Next()
		return p.tsSet(&ast.TSVoidKeyword{}, r.Loc.Start, r.End())

	case js_lexer.TNull:
		p.lexer.Next()
		return p.tsSet(&ast.TSNullKeyword{}, r.Loc.Start, r.End())

	case js_lexer.TThis:
		p.lexer.Next()
		if p.lexer.IsContextualKeyword("is") && !p.lexer.HasNewlineBefore {
			// "this is T" outside a return type position
			p.lexer.Next()
			typ := p.tsType(0)
			name := p.tsSet(&ast.TSThisType{}, r.Loc.Start, r.End())
			ta := p.tsSet(&ast.TSTypeAnnotation{TypeAnnotation: typ}, p.est.byteStart(typ), p.est.byteEnd(typ))
			return p.tsSet(&ast.TSTypePredicate{ParameterName: name, TypeAnnotation: ta}, start, p.estPrevEnd())
		}
		return p.tsSet(&ast.TSThisType{}, r.Loc.Start, r.End())

	case js_lexer.TTrue, js_lexer.TFalse:
		value := p.lexer.Token == js_lexer.TTrue
		p.lexer.Next()
		lit := p.tsSet(&ast.Literal{Raw: p.estc.text(r.Loc.Start, r.End()), Value: value}, r.Loc.Start, r.End())
		return p.tsSet(&ast.TSLiteralType{Literal: lit}, r.Loc.Start, r.End())

	case js_lexer.TStringLiteral, js_lexer.TNumericLiteral, js_lexer.TBigIntegerLiteral:
		lit := p.tsLiteral()
		return p.tsSet(&ast.TSLiteralType{Literal: lit}, r.Loc.Start, r.End())

	case js_lexer.TNoSubstitutionTemplateLiteral:
		cooked := p.lexer.StringLiteral()
		p.lexer.Next()
		s := helpers.UTF16ToString(cooked)
		raw := p.estc.text(r.Loc.Start+1, r.End()-1)
		q := p.tsSet(&ast.TemplateElement{Tail: true, Value: ast.TemplateValue{Raw: raw, Cooked: &s}}, r.Loc.Start, r.End())
		lit := p.tsSet(&ast.TemplateLiteral{Quasis: []ast.Node{q}, Expressions: []ast.Node{}}, r.Loc.Start, r.End())
		return p.tsSet(&ast.TSLiteralType{Literal: lit}, r.Loc.Start, r.End())

	case js_lexer.TTemplateHead:
		return p.tsTemplateLiteralType()

	case js_lexer.TMinus:
		p.lexer.Next()
		if p.lexer.Token != js_lexer.TNumericLiteral && p.lexer.Token != js_lexer.TBigIntegerLiteral {
			p.lexer.Expect(js_lexer.TNumericLiteral)
		}
		lit := p.tsLiteral()
		end := p.est.byteEnd(lit)
		unary := p.tsSet(&ast.UnaryExpression{Operator: "-", Prefix: true, Argument: lit}, start, end)
		return p.tsSet(&ast.TSLiteralType{Literal: unary}, start, end)

	case js_lexer.TTypeof:
		p.lexer.Next()
		var exprName ast.Node
		if p.lexer.Token == js_lexer.TImport {
			exprName = p.tsImportType()
		} else {
			exprName = p.tsEntityName(true)
		}
		n := &ast.TSTypeQuery{ExprName: exprName}
		end := p.est.byteEnd(exprName)
		if !p.lexer.HasNewlineBefore {
			if ta := p.tsTypeArgumentsOpt(false); ta != nil {
				n.TypeArguments = ta
				end = p.est.byteEnd(ta)
			}
		}
		return p.tsSet(n, start, end)

	case js_lexer.TImport:
		return p.tsImportType()

	case js_lexer.TOpenBrace:
		if p.tsIsStartOfMappedType() {
			return p.tsMappedType()
		}
		members, end := p.tsObjectTypeMembers()
		return p.tsSet(&ast.TSTypeLiteral{Members: members}, start, end)

	case js_lexer.TOpenBracket:
		return p.tsTupleType()

	case js_lexer.TOpenParen:
		p.lexer.Next()
		typ := p.tsType(0)
		p.lexer.Expect(js_lexer.TCloseParen)
		return typ
	}

	if p.lexer.IsIdentifierOrKeyword() {
		return p.tsTypeReference()
	}
	p.lexer.Unexpected()
	return nil
}

func (p *parser) tsLiteral() ast.Node {
	r := p.lexer.Range()
	raw := p.estc.text(r.Loc.Start, r.End())
	var n ast.Node
	switch p.lexer.Token {
	case js_lexer.TStringLiteral:
		n = &ast.Literal{Raw: raw, Value: helpers.UTF16ToString(p.lexer.StringLiteral())}
	case js_lexer.TNumericLiteral:
		n = &ast.Literal{Raw: raw, Value: p.lexer.Number}
	case js_lexer.TBigIntegerLiteral:
		p.lexer.Next()
		return p.estc.bigintLiteral(estRange{r.Loc.Start, r.End()})
	default:
		p.lexer.Expect(js_lexer.TStringLiteral)
	}
	p.lexer.Next()
	return p.tsSet(n, r.Loc.Start, r.End())
}

func (p *parser) tsTemplateLiteralType() ast.Node {
	start := p.tsStart()
	n := &ast.TSTemplateLiteralType{Quasis: []ast.Node{}, Types: []ast.Node{}}
	addQuasi := func(isTail bool) {
		r := p.lexer.Range()
		cooked, raw := p.lexer.CookedAndRawTemplateContents()
		q := &ast.TemplateElement{Tail: isTail, Value: ast.TemplateValue{Raw: raw}}
		if cooked != nil {
			s := helpers.UTF16ToString(cooked)
			q.Value.Cooked = &s
		}
		n.Quasis = append(n.Quasis, p.tsSet(q, r.Loc.Start, r.End()))
	}
	addQuasi(false)
	var end int32
	for {
		p.lexer.Next()
		n.Types = append(n.Types, p.tsType(0))
		p.lexer.RescanCloseBraceAsTemplateToken()
		isTail := p.lexer.Token == js_lexer.TTemplateTail
		addQuasi(isTail)
		if isTail {
			end = p.lexer.Range().End()
			p.lexer.Next()
			break
		}
	}
	return p.tsSet(n, start, end)
}

// tsEntityName parses "a", "a.b.c" or, after "typeof", "this.a".
func (p *parser) tsEntityName(allowThis bool) ast.Node {
	start := p.tsStart()
	var name ast.Node
	if allowThis && p.lexer.Token == js_lexer.TThis {
		r := p.lexer.Range()
		p.lexer.Next()
		name = p.tsSet(&ast.ThisExpression{}, r.Loc.Start, r.End())
	} else {
		name = p.tsIdentifier()
	}
	for p.lexer.Token == js_lexer.TDot {
		p.lexer.Next()
		if p.lexer.Token == js_lexer.TLessThan {
			// JSDoc type arguments, as in "Array.<T>"
			break
		}
		var right ast.Node
		if p.lexer.Token == js_lexer.TPrivateIdentifier {
			r := p.lexer.Range()
			right = p.tsSet(&ast.PrivateIdentifier{Name: p.lexer.Identifier.String[1:]}, r.Loc.Start, r.End())
			p.lexer.Next()
		} else {
			right = p.tsIdentifier()
		}
		name = p.tsSet(&ast.TSQualifiedName{Left: name, Right: right}, start, p.est.byteEnd(right))
	}
	return name
}

func (p *parser) tsTypeReference() ast.Node {
	start := p.tsStart()
	typeName := p.tsEntityName(false)
	n := &ast.TSTypeReference{TypeName: typeName}
	end := p.est.byteEnd(typeName)
	if !p.lexer.HasNewlineBefore {
		if ta := p.tsTypeArgumentsOpt(false); ta != nil {
			n.TypeArguments = ta
			end = p.est.byteEnd(ta)
		}
	}
	return p.tsSet(n, start, end)
}

func (p *parser) tsImportType() ast.Node {
	start := p.tsStart()
	p.lexer.Expect(js_lexer.TImport)
	p.lexer.Expect(js_lexer.TOpenParen)
	n := &ast.TSImportType{}
	if p.lexer.Token != js_lexer.TStringLiteral && p.estTSFlavor() {
		// TypeScript parses any type here and reports it in its checker;
		// typescript-estree leaves the argument out
		p.tsType(0)
	} else {
		sr := p.lexer.Range()
		value := helpers.UTF16ToString(p.lexer.StringLiteral())
		p.lexer.Expect(js_lexer.TStringLiteral)
		n.Source = p.estc.stringLiteral(sr.Loc.Start, sr.End(), value)
	}
	if p.lexer.Token == js_lexer.TComma {
		p.lexer.Next()
		if p.lexer.Token != js_lexer.TCloseParen {
			n.Options = p.estc.expr(p.parseExpr(js_ast.LComma))
			if p.lexer.Token == js_lexer.TComma {
				p.lexer.Next()
			}
		}
	}
	end := p.lexer.Range().End()
	p.lexer.Expect(js_lexer.TCloseParen)
	if p.lexer.Token == js_lexer.TDot {
		p.lexer.Next()
		qStart := p.tsStart()
		var q ast.Node = p.tsIdentifier()
		for p.lexer.Token == js_lexer.TDot {
			p.lexer.Next()
			right := p.tsIdentifier()
			q = p.tsSet(&ast.TSQualifiedName{Left: q, Right: right}, qStart, p.est.byteEnd(right))
		}
		n.Qualifier = q
		end = p.est.byteEnd(q)
	}
	if !p.lexer.HasNewlineBefore {
		if ta := p.tsTypeArgumentsOpt(false); ta != nil {
			n.TypeArguments = ta
			end = p.est.byteEnd(ta)
		}
	}
	return p.tsSet(n, start, end)
}

func (p *parser) tsTupleType() ast.Node {
	start := p.tsStart()
	p.lexer.Expect(js_lexer.TOpenBracket)
	elements := []ast.Node{}
	for p.lexer.Token != js_lexer.TCloseBracket {
		elements = append(elements, p.tsTupleElement())
		if p.lexer.Token != js_lexer.TComma {
			break
		}
		p.lexer.Next()
	}
	end := p.lexer.Range().End()
	p.lexer.Expect(js_lexer.TCloseBracket)
	return p.tsSet(&ast.TSTupleType{ElementTypes: elements}, start, end)
}

func (p *parser) tsTupleElement() ast.Node {
	start := p.tsStart()
	isRest := false
	if p.lexer.Token == js_lexer.TDotDotDot {
		isRest = true
		p.lexer.Next()
	}
	innerStart := p.tsStart()

	// "name: T" or "name?: T"
	var element ast.Node
	if p.lexer.IsIdentifierOrKeyword() {
		old := p.lexer
		p.lexer.Next()
		isLabel := p.lexer.Token == js_lexer.TColon
		isOptionalLabel := false
		if p.lexer.Token == js_lexer.TQuestion {
			p.lexer.Next()
			isOptionalLabel = p.lexer.Token == js_lexer.TColon
		}
		p.lexer = old
		if isLabel || isOptionalLabel {
			label := p.tsIdentifier()
			if isOptionalLabel {
				p.lexer.Next()
			}
			p.lexer.Expect(js_lexer.TColon)
			var typ ast.Node
			if p.lexer.Token == js_lexer.TDotDotDot && p.estTSFlavor() {
				// "name: ...T", which TypeScript reports in its checker
				restStart := p.tsStart()
				p.lexer.Next()
				inner := p.tsType(0)
				typ = p.tsSet(&ast.TSRestType{TypeAnnotation: inner}, restStart, p.estPrevEnd())
			} else {
				typ = p.tsType(0)
			}
			element = p.tsSet(&ast.TSNamedTupleMember{Label: label, ElementType: typ, Optional: isOptionalLabel}, innerStart, p.estPrevEnd())
		}
	}
	if element == nil {
		element = p.tsType(0)
		if nullable, ok := element.(*ast.TSJSDocNullableType); ok && nullable.Postfix && !isRest {
			// TypeScript turns a postfix "?" type at the top of a tuple element
			// into an optional type
			inner, _ := nullable.TypeAnnotation.(*ast.TSTypeAnnotation)
			r := nullable.Range
			element = &ast.TSOptionalType{TypeAnnotation: inner.TypeAnnotation}
			ast.SetRange(element, r)
			ast.SetLoc(element, nullable.Loc)
		}
	}
	if isRest {
		return p.tsSet(&ast.TSRestType{TypeAnnotation: element}, start, p.estPrevEnd())
	}
	return element
}

func (p *parser) tsIsStartOfMappedType() bool {
	old := p.lexer
	defer func() { p.lexer = old }()
	p.lexer.Next()
	if p.lexer.Token == js_lexer.TPlus || p.lexer.Token == js_lexer.TMinus {
		p.lexer.Next()
		return p.lexer.IsContextualKeyword("readonly")
	}
	if p.lexer.IsContextualKeyword("readonly") {
		p.lexer.Next()
	}
	if p.lexer.Token != js_lexer.TOpenBracket {
		return false
	}
	p.lexer.Next()
	if !p.lexer.IsIdentifierOrKeyword() {
		return false
	}
	p.lexer.Next()
	return p.lexer.Token == js_lexer.TIn
}

func (p *parser) tsMappedType() ast.Node {
	start := p.tsStart()
	p.lexer.Expect(js_lexer.TOpenBrace)
	n := &ast.TSMappedType{Optional: false}
	if p.lexer.Token == js_lexer.TPlus || p.lexer.Token == js_lexer.TMinus {
		n.Readonly = p.lexer.Raw()
		p.lexer.Next()
		p.lexer.Next() // "readonly"
	} else if p.lexer.IsContextualKeyword("readonly") {
		n.Readonly = true
		p.lexer.Next()
	}
	p.lexer.Expect(js_lexer.TOpenBracket)
	n.Key = p.tsIdentifier()
	p.lexer.Expect(js_lexer.TIn)
	n.Constraint = p.tsType(0)
	if p.lexer.IsContextualKeyword("as") {
		p.lexer.Next()
		n.NameType = p.tsType(0)
	}
	p.lexer.Expect(js_lexer.TCloseBracket)
	if p.lexer.Token == js_lexer.TPlus || p.lexer.Token == js_lexer.TMinus {
		n.Optional = p.lexer.Raw()
		p.lexer.Next()
		p.lexer.Expect(js_lexer.TQuestion)
	} else if p.lexer.Token == js_lexer.TQuestion {
		n.Optional = true
		p.lexer.Next()
	}
	if p.lexer.Token == js_lexer.TColon {
		p.lexer.Next()
		n.TypeAnnotation = p.tsType(0)
	}
	// TypeScript accepts only ";" after the member of a mapped type
	if p.lexer.Token == js_lexer.TSemicolon || (p.lexer.Token == js_lexer.TComma && !p.estTSFlavor()) {
		p.lexer.Next()
	}
	end := p.lexer.Range().End()
	p.lexer.Expect(js_lexer.TCloseBrace)
	return p.tsSet(n, start, end)
}

// tsObjectTypeMembers parses "{ ... }" of a type literal or interface and
// returns the members and the end of the closing brace.
func (p *parser) tsObjectTypeMembers() ([]ast.Node, int32) {
	p.lexer.Expect(js_lexer.TOpenBrace)
	members := []ast.Node{}
	for p.lexer.Token != js_lexer.TCloseBrace {
		members = append(members, p.tsTypeMember())
	}
	end := p.lexer.Range().End()
	p.lexer.Expect(js_lexer.TCloseBrace)
	return members, end
}

// tsMemberSeparator consumes the "," or ";" after a type member and
// returns the end of the member.
func (p *parser) tsMemberSeparator(end int32) int32 {
	switch p.lexer.Token {
	case js_lexer.TComma, js_lexer.TSemicolon:
		end = p.lexer.Range().End()
		p.lexer.Next()
	case js_lexer.TCloseBrace:
	default:
		if !p.lexer.HasNewlineBefore {
			p.lexer.Unexpected()
		}
	}
	return end
}

func (p *parser) tsTypeMember() ast.Node {
	start := p.tsStart()

	// Call signature "(): T" or "<T>(): T"
	if p.lexer.Token == js_lexer.TOpenParen || p.lexer.Token == js_lexer.TLessThan {
		typeParams := p.tsTypeParametersOpt(allowConstModifier)
		params := p.tsParams()
		n := &ast.TSCallSignatureDeclaration{TypeParameters: typeParams, Params: params}
		end := p.estPrevEnd()
		if p.lexer.Token == js_lexer.TColon {
			n.ReturnType = p.tsReturnTypeAnnotation()
			end = p.est.byteEnd(n.ReturnType)
		}
		return p.tsSet(n, start, p.tsMemberSeparator(end))
	}

	// Construct signature "new (): T"
	if p.lexer.Token == js_lexer.TNew {
		old := p.lexer
		p.lexer.Next()
		if p.lexer.Token == js_lexer.TOpenParen || p.lexer.Token == js_lexer.TLessThan {
			typeParams := p.tsTypeParametersOpt(allowConstModifier)
			params := p.tsParams()
			n := &ast.TSConstructSignatureDeclaration{TypeParameters: typeParams, Params: params}
			end := p.estPrevEnd()
			if p.lexer.Token == js_lexer.TColon {
				n.ReturnType = p.tsReturnTypeAnnotation()
				end = p.est.byteEnd(n.ReturnType)
			}
			return p.tsSet(n, start, p.tsMemberSeparator(end))
		}
		p.lexer = old
	}

	// Modifiers
	readonly := false
	isStatic := false
	accessibility := ""
	for p.lexer.Token == js_lexer.TIdentifier {
		word := p.lexer.Raw()
		if word != "readonly" && word != "static" && word != "public" && word != "private" && word != "protected" && word != "declare" && word != "abstract" && word != "override" {
			break
		}
		old := p.lexer
		p.lexer.Next()
		if !p.tsCanFollowModifier() {
			p.lexer = old
			break
		}
		switch word {
		case "readonly":
			readonly = true
		case "static":
			isStatic = true
		case "public", "private", "protected":
			accessibility = word
		}
	}

	// Index signature "[key: T]: U"
	if p.lexer.Token == js_lexer.TOpenBracket && p.tsIsIndexSignature() {
		n := p.tsIndexSignature(start)
		sig := n.(*ast.TSIndexSignature)
		sig.Readonly = readonly
		sig.Static = isStatic
		sig.Accessibility = accessibility
		return p.tsSet(n, start, p.tsMemberSeparator(p.est.byteEnd(n)))
	}

	// "get x(): T" and "set x(v: T)"
	kind := "method"
	if p.lexer.IsContextualKeyword("get") || p.lexer.IsContextualKeyword("set") {
		word := p.lexer.Raw()
		old := p.lexer
		p.lexer.Next()
		if p.tsCanFollowModifier() && p.lexer.Token != js_lexer.TOpenParen && p.lexer.Token != js_lexer.TLessThan {
			kind = word
		} else {
			p.lexer = old
		}
	}

	key, computed := p.tsPropertyName()
	optional := false
	if p.lexer.Token == js_lexer.TQuestion {
		optional = true
		p.lexer.Next()
	}
	if p.lexer.Token == js_lexer.TOpenParen || p.lexer.Token == js_lexer.TLessThan {
		typeParams := p.tsTypeParametersOpt(allowConstModifier)
		params := p.tsParams()
		n := &ast.TSMethodSignature{Key: key, Computed: computed, Optional: optional, Kind: kind, TypeParameters: typeParams, Params: params,
			Readonly: readonly, Static: isStatic, Accessibility: accessibility}
		end := p.estPrevEnd()
		if p.lexer.Token == js_lexer.TColon {
			n.ReturnType = p.tsReturnTypeAnnotation()
			end = p.est.byteEnd(n.ReturnType)
		}
		if kind != "method" && p.lexer.Token == js_lexer.TOpenBrace {
			// TypeScript parses the body of an accessor signature and reports
			// it in its checker, and typescript-estree leaves the body out
			scopeIndex := p.pushScopeForParsePass(js_ast.ScopeFunctionArgs, logger.Loc{Start: start})
			p.parseFnBody(fnOrArrowDataParse{})
			p.popAndDiscardScope(scopeIndex)
			end = p.estPrevEnd()
		}
		return p.tsSet(n, start, p.tsMemberSeparator(end))
	}
	n := &ast.TSPropertySignature{Key: key, Computed: computed, Optional: optional, Readonly: readonly, Static: isStatic, Accessibility: accessibility}
	end := p.estPrevEnd()
	if p.lexer.Token == js_lexer.TColon {
		n.TypeAnnotation = p.tsTypeAnnotation()
		end = p.est.byteEnd(n.TypeAnnotation)
	}
	return p.tsSet(n, start, p.tsMemberSeparator(end))
}

// tsCanFollowModifier reports whether the current token can follow a
// modifier keyword such as "readonly", which means the keyword was a
// modifier and not a property name.
func (p *parser) tsCanFollowModifier() bool {
	switch p.lexer.Token {
	case js_lexer.TOpenBracket, js_lexer.TOpenBrace, js_lexer.TAsterisk, js_lexer.TDotDotDot,
		js_lexer.TStringLiteral, js_lexer.TNumericLiteral, js_lexer.TBigIntegerLiteral, js_lexer.TPrivateIdentifier:
		return true
	}
	return p.lexer.IsIdentifierOrKeyword()
}

func (p *parser) tsIsIndexSignature() bool {
	old := p.lexer
	defer func() { p.lexer = old }()
	p.lexer.Next()
	if p.lexer.Token == js_lexer.TDotDotDot || p.lexer.Token == js_lexer.TCloseBracket {
		return true
	}
	if p.lexer.IsContextualKeyword("public") || p.lexer.IsContextualKeyword("private") ||
		p.lexer.IsContextualKeyword("protected") || p.lexer.IsContextualKeyword("readonly") {
		p.lexer.Next()
		if p.lexer.IsIdentifierOrKeyword() {
			return true
		}
	} else if !p.lexer.IsIdentifierOrKeyword() {
		return false
	} else {
		p.lexer.Next()
	}
	if p.lexer.Token == js_lexer.TColon || p.lexer.Token == js_lexer.TComma {
		return true
	}
	if p.lexer.Token != js_lexer.TQuestion {
		return false
	}
	p.lexer.Next()
	return p.lexer.Token == js_lexer.TColon || p.lexer.Token == js_lexer.TComma || p.lexer.Token == js_lexer.TCloseBracket
}

// tsIndexSignature parses "[key: T]: U" without the separator.
func (p *parser) tsIndexSignature(start int32) ast.Node {
	p.lexer.Expect(js_lexer.TOpenBracket)
	params := []ast.Node{}
	for p.lexer.Token != js_lexer.TCloseBracket {
		// TypeScript parses rest and optional index signature parameters and
		// reports them in its checker
		paramStart := p.tsStart()
		isRest := false
		if p.lexer.Token == js_lexer.TDotDotDot {
			isRest = true
			p.lexer.Next()
		}
		id := p.tsIdentifier()
		end := p.est.byteEnd(id)
		if p.lexer.Token == js_lexer.TQuestion {
			id.Optional = true
			end = p.lexer.Range().End()
			p.lexer.Next()
		}
		var typeAnnotation ast.Node
		if p.lexer.Token == js_lexer.TColon {
			typeAnnotation = p.tsTypeAnnotation()
			end = p.est.byteEnd(typeAnnotation)
		}
		if isRest {
			rest := &ast.RestElement{Argument: id, TypeAnnotation: typeAnnotation}
			params = append(params, p.tsSet(rest, paramStart, end))
		} else {
			id.TypeAnnotation = typeAnnotation
			params = append(params, p.tsSet(id, paramStart, end))
		}
		if p.lexer.Token != js_lexer.TComma {
			break
		}
		p.lexer.Next()
	}
	end := p.lexer.Range().End()
	p.lexer.Expect(js_lexer.TCloseBracket)
	n := &ast.TSIndexSignature{Parameters: params}
	if p.lexer.Token == js_lexer.TColon {
		n.TypeAnnotation = p.tsTypeAnnotation()
		end = p.est.byteEnd(n.TypeAnnotation)
	}
	return p.tsSet(n, start, end)
}

// tsPropertyName parses the name of a type member: an identifier, a
// string, a number, a private name or a computed "[expr]".
func (p *parser) tsPropertyName() (ast.Node, bool) {
	r := p.lexer.Range()
	switch p.lexer.Token {
	case js_lexer.TStringLiteral, js_lexer.TNumericLiteral, js_lexer.TBigIntegerLiteral:
		return p.tsLiteral(), false
	case js_lexer.TPrivateIdentifier:
		name := p.lexer.Identifier.String
		p.lexer.Next()
		return p.tsSet(&ast.PrivateIdentifier{Name: name[1:]}, r.Loc.Start, r.End()), false
	case js_lexer.TOpenBracket:
		p.lexer.Next()
		expr := p.parseExpr(js_ast.LComma)
		p.lexer.Expect(js_lexer.TCloseBracket)
		return p.estc.expr(expr), true
	}
	return p.tsIdentifier(), false
}

// tsParams parses a parameter list "(a: T, b?: U, ...c: V[])".
func (p *parser) tsParams() []ast.Node {
	p.lexer.Expect(js_lexer.TOpenParen)
	params := []ast.Node{}
	for p.lexer.Token != js_lexer.TCloseParen {
		params = append(params, p.tsParam())
		if p.lexer.Token != js_lexer.TComma {
			break
		}
		p.lexer.Next()
	}
	p.lexer.Expect(js_lexer.TCloseParen)
	return params
}

// tsParam parses one parameter of a function type or signature. It uses
// esbuild's binding parser for the pattern and adds the type syntax.
func (p *parser) tsParam() ast.Node {
	start := p.tsStart()

	// Accessibility modifiers are not valid here but TypeScript parses them
	for p.lexer.Token == js_lexer.TIdentifier {
		word := p.lexer.Raw()
		if word != "public" && word != "private" && word != "protected" && word != "readonly" && word != "override" {
			break
		}
		old := p.lexer
		p.lexer.Next()
		if !p.lexer.IsIdentifierOrKeyword() && p.lexer.Token != js_lexer.TOpenBrace && p.lexer.Token != js_lexer.TOpenBracket {
			p.lexer = old
			break
		}
	}

	isRest := false
	if p.lexer.Token == js_lexer.TDotDotDot {
		isRest = true
		p.lexer.Next()
	}
	patternStart := p.tsStart()
	var pattern ast.Node
	if p.lexer.Token == js_lexer.TThis {
		r := p.lexer.Range()
		p.lexer.Next()
		pattern = p.tsSet(&ast.Identifier{Name: "this"}, r.Loc.Start, r.End())
	} else if p.lexer.Token == js_lexer.TIdentifier || p.lexer.Token == js_lexer.TOpenBracket || p.lexer.Token == js_lexer.TOpenBrace {
		binding := p.parseBinding(parseBindingOpts{})
		pattern = p.estc.binding(binding)
	} else {
		pattern = p.tsIdentifier()
	}
	end := p.est.byteEnd(pattern)
	optional := false
	if p.lexer.Token == js_lexer.TQuestion {
		optional = true
		end = p.lexer.Range().End()
		p.lexer.Next()
	}
	var typeAnnotation ast.Node
	if p.lexer.Token == js_lexer.TColon {
		typeAnnotation = p.tsTypeAnnotation()
		end = p.est.byteEnd(typeAnnotation)
	}
	if p.lexer.Token == js_lexer.TEquals {
		// Initializers are not valid here but TypeScript parses them
		p.lexer.Next()
		value := p.parseExpr(js_ast.LComma)
		right := p.estc.expr(value)
		setPatternTS(pattern, typeAnnotation, optional)
		p.tsSet(pattern, patternStart, end)
		return p.tsSet(&ast.AssignmentPattern{Left: pattern, Right: right}, start, p.est.byteEnd(right))
	}
	if isRest {
		rest := &ast.RestElement{Argument: pattern, TypeAnnotation: typeAnnotation, Optional: optional}
		return p.tsSet(rest, start, end)
	}
	setPatternTS(pattern, typeAnnotation, optional)
	return p.tsSet(pattern, patternStart, end)
}

func setPatternTS(pattern ast.Node, typeAnnotation ast.Node, optional bool) {
	switch n := pattern.(type) {
	case *ast.Identifier:
		n.TypeAnnotation = typeAnnotation
		n.Optional = optional
	case *ast.ArrayPattern:
		n.TypeAnnotation = typeAnnotation
		n.Optional = optional
	case *ast.ObjectPattern:
		n.TypeAnnotation = typeAnnotation
		n.Optional = optional
	}
}

// tsTypeParametersOpt parses "<T, U extends V = W>" if present.
func (p *parser) tsTypeParametersOpt(flags typeParameterFlags) ast.Node {
	if p.lexer.Token != js_lexer.TLessThan {
		return nil
	}
	start := p.tsStart()
	p.lexer.Next()
	params := []ast.Node{}
	for p.lexer.Token != js_lexer.TGreaterThan {
		paramStart := p.tsStart()
		param := &ast.TSTypeParameter{}
		for {
			if p.lexer.Token == js_lexer.TConst {
				param.Const = true
				p.lexer.Next()
				continue
			}
			if p.lexer.Token == js_lexer.TIn {
				param.In = true
				p.lexer.Next()
				continue
			}
			if p.lexer.IsContextualKeyword("out") {
				old := p.lexer
				p.lexer.Next()
				if p.lexer.Token == js_lexer.TIdentifier || p.lexer.Token == js_lexer.TIn || p.lexer.Token == js_lexer.TConst {
					param.Out = true
					continue
				}
				p.lexer = old
			}
			break
		}
		param.Name = p.tsIdentifier()
		end := p.est.byteEnd(param.Name)
		if p.lexer.Token == js_lexer.TExtends {
			p.lexer.Next()
			param.Constraint = p.tsType(0)
			end = p.estPrevEnd()
		}
		if p.lexer.Token == js_lexer.TEquals {
			p.lexer.Next()
			param.Default = p.tsType(0)
			end = p.estPrevEnd()
		}
		params = append(params, p.tsSet(param, paramStart, end))
		if p.lexer.Token != js_lexer.TComma {
			break
		}
		p.lexer.Next()
	}
	end := p.lexer.Loc().Start + 1
	p.lexer.ExpectGreaterThan(false)
	return p.tsSet(&ast.TSTypeParameterDeclaration{Params: params}, start, end)
}

// tsTypeArgumentsOpt parses "<T, U>" if present. In a JSX element the
// token after ">" is scanned as JSX.
func (p *parser) tsTypeArgumentsOpt(isInsideJSXElement bool) ast.Node {
	switch p.lexer.Token {
	case js_lexer.TLessThan, js_lexer.TLessThanEquals, js_lexer.TLessThanLessThan, js_lexer.TLessThanLessThanEquals:
	default:
		return nil
	}
	start := p.tsStart()
	p.lexer.ExpectLessThan(false)
	params := []ast.Node{}
	for p.lexer.Token != js_lexer.TGreaterThan {
		params = append(params, p.tsType(0))
		if p.lexer.Token != js_lexer.TComma {
			break
		}
		p.lexer.Next()
	}
	end := p.lexer.Loc().Start + 1
	p.lexer.ExpectGreaterThan(isInsideJSXElement)
	return p.tsSet(&ast.TSTypeParameterInstantiation{Params: params}, start, end)
}

// tsTryTypeArgumentsInExpression parses type arguments after an
// expression, as in "f<T>()", and backtracks if the tokens that follow
// show that the "<" is a comparison. It returns nil after backtracking.
func (p *parser) tsTryTypeArgumentsInExpression() (result ast.Node) {
	old := p.lexer
	p.lexer.IsLogDisabled = true
	defer func() {
		r := recover()
		if _, isLexerPanic := r.(js_lexer.LexerPanic); isLexerPanic {
			p.lexer = old
			result = nil
		} else if r != nil {
			panic(r)
		}
	}()
	switch p.lexer.Token {
	case js_lexer.TLessThan, js_lexer.TLessThanLessThan:
	default:
		return nil
	}
	start := p.tsStart()
	p.lexer.ExpectLessThan(false)
	params := []ast.Node{}
	for {
		params = append(params, p.tsType(0))
		if p.lexer.Token != js_lexer.TComma {
			break
		}
		p.lexer.Next()
		if p.lexer.Token == js_lexer.TGreaterThan {
			// TypeScript accepts a trailing comma and reports it in its checker
			break
		}
	}
	end := p.lexer.Range().End()
	p.lexer.Expect(js_lexer.TGreaterThan)
	if !p.tsCanFollowTypeArgumentsInExpression() {
		p.lexer.Unexpected()
	}
	p.lexer.IsLogDisabled = old.IsLogDisabled
	return p.tsSet(&ast.TSTypeParameterInstantiation{Params: params}, start, end)
}

// tsTryTypeParametersThenOpenParen parses type parameters that must be
// followed by "(", backtracking otherwise.
func (p *parser) tsTryTypeParametersThenOpenParen() (result ast.Node) {
	old := p.lexer
	p.lexer.IsLogDisabled = true
	defer func() {
		r := recover()
		if _, isLexerPanic := r.(js_lexer.LexerPanic); isLexerPanic {
			p.lexer = old
			result = nil
		} else if r != nil {
			panic(r)
		}
	}()
	typeParams := p.tsTypeParametersOpt(allowConstModifier)
	if p.lexer.Token != js_lexer.TOpenParen {
		p.lexer.Unexpected()
	}
	p.lexer.IsLogDisabled = old.IsLogDisabled
	return typeParams
}

// tsTryArrowReturnType parses ": T" before "=>" of an arrow function,
// backtracking if no "=>" follows.
func (p *parser) tsTryArrowReturnType() (result ast.Node) {
	old := p.lexer
	p.lexer.IsLogDisabled = true
	defer func() {
		r := recover()
		if _, isLexerPanic := r.(js_lexer.LexerPanic); isLexerPanic {
			p.lexer = old
			result = nil
		} else if r != nil {
			panic(r)
		}
	}()
	returnType := p.tsReturnTypeAnnotation()
	if p.lexer.Token != js_lexer.TEqualsGreaterThan {
		p.lexer.Unexpected()
	}
	p.lexer.IsLogDisabled = old.IsLogDisabled
	return returnType
}

// tsHeritage parses "A.B<C>" in "extends" and "implements" clauses.
func (p *parser) tsHeritage(isClassImplements bool) ast.Node {
	start := p.tsStart()
	expr := p.tsEntityExpression()
	end := p.est.byteEnd(expr)
	ta := p.tsTypeArgumentsOpt(false)
	if ta != nil {
		end = p.est.byteEnd(ta)
	}
	if isClassImplements {
		return p.tsSet(&ast.TSClassImplements{Expression: expr, TypeArguments: ta}, start, end)
	}
	return p.tsSet(&ast.TSInterfaceHeritage{Expression: expr, TypeArguments: ta}, start, end)
}

// tsEntityExpression parses "a.b.c" as an Identifier or MemberExpression.
func (p *parser) tsEntityExpression() ast.Node {
	start := p.tsStart()
	var expr ast.Node = p.tsIdentifier()
	for p.lexer.Token == js_lexer.TDot {
		p.lexer.Next()
		prop := p.tsIdentifier()
		expr = p.tsSet(&ast.MemberExpression{Object: expr, Property: prop}, start, p.est.byteEnd(prop))
	}
	return expr
}
