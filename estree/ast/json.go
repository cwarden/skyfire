package ast

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
)

// Flavor selects which properties MarshalJSON writes.
type Flavor uint8

const (
	// FlavorESTree writes only the properties that espree produces. The
	// TypeScript properties of shared node types (such as
	// Identifier.decorators) are left out.
	FlavorESTree Flavor = 1
	// FlavorTSESTree writes all properties, as typescript-estree does. The
	// zero Flavor is treated as FlavorTSESTree.
	FlavorTSESTree Flavor = 2
	// FlavorBabel writes the properties that @babel/eslint-parser produces:
	// espree's properties, the decorators of classes and class members when
	// there are any, and ImportExpression.attributes.
	FlavorBabel Flavor = 3
)

type propMeta struct {
	name        string
	espree      bool
	nullable    bool
	undefinable bool
	// anyType is set for properties of Go type any, for which only nil is
	// an absent value
	anyType bool
	// omitFalse is set for boolean properties that are left out when false
	omitFalse bool
}

// MarshalJSON writes node as JSON in the shape that espree (FlavorESTree),
// typescript-estree (FlavorTSESTree) or @babel/eslint-parser (FlavorBabel)
// produces, without parent properties. A RegExp literal value is written as null and a BigInt
// literal value as its decimal string.
func MarshalJSON(node Node, flavor Flavor) ([]byte, error) {
	var b bytes.Buffer
	w := &jsonWriter{b: &b, flavor: flavor}
	w.node(node)
	if w.err != nil {
		return nil, w.err
	}
	return b.Bytes(), nil
}

type jsonWriter struct {
	b      *bytes.Buffer
	flavor Flavor
	err    error

	// Member and call expressions that Babel builds without an "optional"
	// property: the chain of an unparenthesized decorator such as @a.b()
	noOptional map[Node]bool
}

// str writes s as a JSON string. A string value can hold a lone surrogate,
// such as the value of "\uD800", encoded as WTF-8; it is written as a
// "\uXXXX" escape so that a JSON reader gets the same UTF-16 string as the
// reference parsers produce.
func (w *jsonWriter) str(s string) {
	data, _ := json.Marshal(s)
	if !hasWTF8Surrogate(s) {
		w.b.Write(data)
		return
	}
	w.b.WriteByte('"')
	segment := 0
	for i := 0; i+2 < len(s); i++ {
		if isWTF8Surrogate(s, i) {
			data, _ := json.Marshal(s[segment:i])
			w.b.Write(data[1 : len(data)-1])
			unit := 0xD000 | rune(s[i+1]&0x3F)<<6 | rune(s[i+2]&0x3F)
			fmt.Fprintf(w.b, `\u%04x`, unit)
			i += 2
			segment = i + 1
		}
	}
	data, _ = json.Marshal(s[segment:])
	w.b.Write(data[1:])
}

func isWTF8Surrogate(s string, i int) bool {
	return s[i] == 0xED && s[i+1] >= 0xA0 && s[i+1] <= 0xBF && s[i+2] >= 0x80 && s[i+2] <= 0xBF
}

func hasWTF8Surrogate(s string) bool {
	for i := 0; i+2 < len(s); i++ {
		if isWTF8Surrogate(s, i) {
			return true
		}
	}
	return false
}

func (w *jsonWriter) rangeLoc(r Range, loc SourceLocation) {
	fmt.Fprintf(w.b, `"range":[%d,%d],"loc":{"start":{"line":%d,"column":%d},"end":{"line":%d,"column":%d}}`,
		r[0], r[1], loc.Start.Line, loc.Start.Column, loc.End.Line, loc.End.Column)
}

func (w *jsonWriter) node(n Node) {
	if n == nil {
		w.b.WriteString("null")
		return
	}
	if p, ok := n.(*Program); ok {
		w.program(p)
		return
	}
	if d, ok := n.(*Decorator); ok && w.flavor == FlavorBabel {
		w.markDecoratorChain(d)
	}
	w.b.WriteString(`{"type":`)
	w.str(n.Type())
	for _, meta := range propInfo[n.Type()] {
		if w.flavor == FlavorESTree && !meta.espree {
			continue
		}
		if w.flavor == FlavorBabel && !meta.espree && !(meta.name == "decorators" && hasBabelDecorators(n)) && n.Type() != "Decorator" {
			continue
		}
		if w.flavor == FlavorBabel && meta.name == "optional" && w.noOptional[n] {
			continue
		}
		value, _ := n.Prop(meta.name)
		if b, ok := value.(bool); ok && !b && meta.omitFalse {
			continue
		}
		if (meta.anyType && value == nil) || (!meta.anyType && isAbsent(value)) {
			if !meta.nullable && meta.undefinable {
				continue
			}
			if meta.nullable {
				value = nil
			}
			if !meta.nullable {
				if _, isString := value.(string); isString {
					// A string property that is always present
				} else if _, isList := value.([]Node); !isList {
					// A required child that is missing
					value = nil
				}
			}
		}
		w.b.WriteString(",")
		w.str(meta.name)
		w.b.WriteString(":")
		w.value(value)
	}
	if w.flavor == FlavorESTree && n.Type() == "JSXOpeningFragment" {
		// acorn-jsx gives opening fragments the properties of an opening element
		w.b.WriteString(`,"attributes":[],"selfClosing":false`)
	}
	if t, ok := n.(*JSXText); ok && w.flavor == FlavorESTree && strings.HasSuffix(t.Raw, "n") {
		// acorn-jsx builds JSXText with acorn's literal parser, which gives a
		// literal whose raw text ends in "n" a "bigint" property holding its value
		w.b.WriteString(`,"bigint":`)
		w.str(t.Value)
	}
	if e, ok := n.(*ImportExpression); ok && w.flavor == FlavorBabel {
		// Babel sets "attributes" to the same node as "options"
		w.b.WriteString(`,"attributes":`)
		w.node(e.Options)
	}
	w.b.WriteString(",")
	w.rangeLoc(n.GetRange(), n.GetLoc())
	w.b.WriteString("}")
}

// hasBabelDecorators reports whether n is a class or class member with
// decorators. Babel sets the decorators property only on those nodes and
// only when the list is not empty.
func hasBabelDecorators(n Node) bool {
	switch n := n.(type) {
	case *ClassDeclaration:
		return len(n.Decorators) > 0
	case *ClassExpression:
		return len(n.Decorators) > 0
	case *PropertyDefinition:
		return len(n.Decorators) > 0
	case *MethodDefinition:
		return len(n.Decorators) > 0
	}
	return false
}

// markDecoratorChain records the member and call expressions of a
// decorator that is not parenthesized. Babel parses such a decorator
// (@a.b.c or @a.b()) with its own code, which leaves out the "optional"
// property. A parenthesized decorator expression ends before the
// decorator's closing parenthesis.
func (w *jsonWriter) markDecoratorChain(d *Decorator) {
	if d.Expression == nil || d.Expression.GetRange()[1] != d.Range[1] {
		return
	}
	if w.noOptional == nil {
		w.noOptional = make(map[Node]bool)
	}
	for e := d.Expression; e != nil; {
		switch x := e.(type) {
		case *CallExpression:
			w.noOptional[x] = true
			e = x.Callee
		case *MemberExpression:
			w.noOptional[x] = true
			e = x.Object
		default:
			e = nil
		}
	}
}

func isAbsent(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case Node:
		return v == nil
	case string:
		return v == ""
	case *string:
		return v == nil
	case *RegExpInfo:
		return v == nil
	}
	return false
}

func (w *jsonWriter) value(value any) {
	switch v := value.(type) {
	case nil:
		w.b.WriteString("null")
	case Node:
		w.node(v)
	case []Node:
		w.b.WriteString("[")
		for i, c := range v {
			if i > 0 {
				w.b.WriteString(",")
			}
			w.node(c)
		}
		w.b.WriteString("]")
	case string:
		w.str(v)
	case *string:
		if v == nil {
			w.b.WriteString("null")
		} else {
			w.str(*v)
		}
	case bool:
		w.b.WriteString(strconv.FormatBool(v))
	case float64:
		if math.IsInf(v, 0) || math.IsNaN(v) {
			w.b.WriteString("null")
		} else {
			data, _ := json.Marshal(v)
			w.b.Write(data)
		}
	case *big.Int:
		if v == nil {
			w.b.WriteString("null")
		} else {
			w.str(v.String())
		}
	case *RegExpInfo:
		if v == nil {
			w.b.WriteString("null")
		} else {
			w.b.WriteString(`{"pattern":`)
			w.str(v.Pattern)
			w.b.WriteString(`,"flags":`)
			w.str(v.Flags)
			w.b.WriteString("}")
		}
	case TemplateValue:
		w.b.WriteString(`{"raw":`)
		w.str(v.Raw)
		w.b.WriteString(`,"cooked":`)
		if v.Cooked == nil {
			w.b.WriteString("null")
		} else {
			w.str(*v.Cooked)
		}
		w.b.WriteString("}")
	default:
		if w.err == nil {
			w.err = fmt.Errorf("unsupported property value %T", value)
		}
	}
}

func (w *jsonWriter) program(p *Program) {
	w.b.WriteString(`{"type":"Program","body":`)
	w.value(p.Body)
	w.b.WriteString(`,"sourceType":`)
	w.str(p.SourceType)
	w.b.WriteString(`,"tokens":[`)
	for i, t := range p.Tokens {
		if i > 0 {
			w.b.WriteString(",")
		}
		w.b.WriteString(`{"type":`)
		w.str(t.Type)
		w.b.WriteString(`,"value":`)
		w.str(t.Value)
		if t.Regex != nil {
			w.b.WriteString(`,"regex":`)
			w.value(t.Regex)
		}
		w.b.WriteString(",")
		w.rangeLoc(t.Range, t.Loc)
		w.b.WriteString("}")
	}
	w.b.WriteString(`],"comments":[`)
	for i, c := range p.Comments {
		if i > 0 {
			w.b.WriteString(",")
		}
		w.b.WriteString(`{"type":`)
		w.str(c.Type)
		w.b.WriteString(`,"value":`)
		w.str(c.Value)
		w.b.WriteString(",")
		w.rangeLoc(c.Range, c.Loc)
		w.b.WriteString("}")
	}
	w.b.WriteString("],")
	w.rangeLoc(p.Range, p.Loc)
	w.b.WriteString("}")
}
