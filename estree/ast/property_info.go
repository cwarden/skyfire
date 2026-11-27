package ast

// PropertyInfo describes an ESTree property of a node type.
type PropertyInfo struct {
	// ESTree is set for properties that espree produces. The other
	// properties of a node type are typescript-estree's TypeScript
	// properties.
	ESTree bool
	// Nullable is set for properties whose absent value is null.
	Nullable bool
	// Undefinable is set for properties that typescript-estree leaves out
	// (undefined) when they have no value.
	Undefinable bool
}

// LookupProperty returns what is known about a property of a node type.
// It reports false for properties the node type does not have and for
// type, range, loc and parent.
func LookupProperty(nodeType, name string) (PropertyInfo, bool) {
	for _, meta := range propInfo[nodeType] {
		if meta.name == name {
			return PropertyInfo{ESTree: meta.espree, Nullable: meta.nullable, Undefinable: meta.undefinable}, true
		}
	}
	return PropertyInfo{}, false
}

// IsAbsentValue reports whether a value that Node.Prop returns stands for
// an absent property value: a nil node or pointer, or an empty string.
func IsAbsentValue(value any) bool {
	return isAbsent(value)
}
