#!/usr/bin/env node
// Writes spec.json, the description of ESTree node types that gen.go turns
// into Go types. The node types and their properties come from the
// "ast-spec.d.ts" file of @typescript-eslint/types, read with the TypeScript
// compiler API. The child key order comes from @typescript-eslint/visitor-keys
// and from the eslint-visitor-keys version that espree uses. The list of
// properties that espree produces comes from running espree on
// estree/testdata/samples/espree-nodes.js.
//
// Usage: ESTREE_NODE_MODULES=/path/to/node_modules node extract-spec.js > spec.json

"use strict";

const path = require("path");
const fs = require("fs");

const modulesDir = process.env.ESTREE_NODE_MODULES;
if (!modulesDir) {
	console.error("set ESTREE_NODE_MODULES");
	process.exit(2);
}
const req = require("module").createRequire(path.join(path.resolve(modulesDir), "..", "resolve.js"));
const ts = req("typescript");
const tsVisitorKeys = req("@typescript-eslint/visitor-keys").visitorKeys;
const espreeRequire = require("module").createRequire(req.resolve("espree"));
const espreeVisitorKeys = espreeRequire("eslint-visitor-keys").KEYS;
const espree = req("espree");

const specFile = path.join(path.dirname(req.resolve("@typescript-eslint/types")), "generated", "ast-spec.d.ts");
const program = ts.createProgram([specFile], { noEmit: true, strict: true });
const checker = program.getTypeChecker();
const sourceFile = program.getSourceFile(specFile);

// classify describes a property type as one of:
//   node, nodes (array of nodes), string, number, boolean, value (literal
//   values), object (a fixed object such as TemplateElement.value)
// plus whether the property can be null or undefined.
function classify(type) {
	const result = { kinds: new Set(), nullable: false, undefinable: false, literals: new Set() };
	const parts = type.isUnion() ? type.types : [type];
	for (const t of parts) {
		const flags = t.flags;
		if (flags & ts.TypeFlags.Null) {
			result.nullable = true;
		} else if (flags & ts.TypeFlags.Undefined) {
			result.undefinable = true;
		} else if (flags & (ts.TypeFlags.String | ts.TypeFlags.StringLiteral)) {
			result.kinds.add("string");
			if (flags & ts.TypeFlags.StringLiteral) {
				result.literals.add(t.value);
			}
		} else if (flags & (ts.TypeFlags.Number | ts.TypeFlags.NumberLiteral)) {
			result.kinds.add("number");
		} else if (flags & (ts.TypeFlags.Boolean | ts.TypeFlags.BooleanLiteral)) {
			result.kinds.add("boolean");
		} else if (flags & (ts.TypeFlags.BigInt | ts.TypeFlags.BigIntLiteral)) {
			result.kinds.add("bigint");
		} else if (checker.isArrayType(t)) {
			const elem = checker.getTypeArguments(t)[0];
			const inner = classify(elem);
			if (inner.kinds.has("node")) {
				result.kinds.add(inner.nullable ? "nodes-with-null" : "nodes");
			} else {
				result.kinds.add("array:" + [...inner.kinds].join("|"));
			}
		} else if (t.getProperty && t.getProperty("type") && t.getProperty("range")) {
			result.kinds.add("node");
		} else if (t.symbol && t.symbol.name === "RegExp") {
			result.kinds.add("regexp");
		} else if (flags & ts.TypeFlags.Object) {
			result.kinds.add("object");
		} else {
			result.kinds.add("other:" + checker.typeToString(t));
		}
	}
	return result;
}

const nodeTypes = {};
function visit(node) {
	if (ts.isInterfaceDeclaration(node)) {
		const sym = checker.getSymbolAtLocation(node.name);
		const type = checker.getDeclaredTypeOfSymbol(sym);
		const typeProp = type.getProperty("type");
		if (typeProp) {
			const tt = checker.getTypeOfSymbolAtLocation(typeProp, node);
			const isNodeType =
				tt.flags & ts.TypeFlags.EnumLiteral &&
				!(tt.isUnion && tt.isUnion()) &&
				tt.symbol &&
				checker.getFullyQualifiedName(tt.symbol).includes("AST_NODE_TYPES.");
			if (isNodeType) {
				const name = tt.value;
				if (typeof name === "string") {
					const entry = (nodeTypes[name] = nodeTypes[name] || { interfaces: [], props: {} });
					entry.interfaces.push(node.name.text);
					for (const prop of type.getProperties()) {
						const pname = prop.getName();
						if (pname === "type" || pname === "range" || pname === "loc" || pname === "parent") {
							continue;
						}
						const ptype = checker.getTypeOfSymbolAtLocation(prop, node);
						const c = classify(ptype);
						const optional = (prop.flags & ts.SymbolFlags.Optional) !== 0;
						const p = (entry.props[pname] = entry.props[pname] || {
							kinds: new Set(),
							literals: new Set(),
							nullable: false,
							undefinable: false,
							count: 0,
						});
						p.count++;
						c.kinds.forEach((k) => p.kinds.add(k));
						c.literals.forEach((k) => p.literals.add(k));
						p.nullable = p.nullable || c.nullable;
						p.undefinable = p.undefinable || c.undefinable || optional;
					}
				}
			}
		}
	}
	ts.forEachChild(node, visit);
}
visit(sourceFile);

// Collect the properties that espree produces for each node type.
const espreeProps = {};
const sample = fs.readFileSync(path.join(__dirname, "..", "..", "testdata", "samples", "espree-nodes.js"), "utf8");
function collect(n) {
	if (Array.isArray(n)) {
		n.forEach(collect);
		return;
	}
	if (!n || typeof n !== "object" || typeof n.type !== "string") {
		return;
	}
	const set = (espreeProps[n.type] = espreeProps[n.type] || new Set());
	for (const k of Object.keys(n)) {
		set.add(k);
		collect(n[k]);
	}
}
collect(
	espree.parse(sample, {
		ecmaVersion: "latest",
		sourceType: "module",
		ecmaFeatures: { jsx: true },
	}),
);
collect(espree.parse('"use strict"; with (a) {}'.slice(14), { ecmaVersion: "latest", sourceType: "script" }));
collect(espree.parse('"use strict";', { ecmaVersion: "latest", sourceType: "script" }));

const out = { nodes: {} };
for (const name of Object.keys(nodeTypes).sort()) {
	const entry = nodeTypes[name];
	const props = {};
	for (const pname of Object.keys(entry.props).sort()) {
		const p = entry.props[pname];
		props[pname] = {
			kinds: [...p.kinds].sort(),
			literals: [...p.literals].sort(),
			nullable: p.nullable,
			undefinable: p.undefinable || p.count < entry.interfaces.length,
			espree: espreeProps[name] ? espreeProps[name].has(pname) : false,
		};
	}
	out.nodes[name] = {
		props,
		tsKeys: tsVisitorKeys[name] || [],
		espreeKeys: espreeVisitorKeys[name] || null,
		espree: !!espreeVisitorKeys[name],
	};
}
process.stdout.write(JSON.stringify(out, null, "\t") + "\n");
