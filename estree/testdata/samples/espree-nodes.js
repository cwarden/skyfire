// This file uses every ESTree node type that espree produces, so that
// extract-spec.js can record which properties espree sets on each type.
import def, { a as b, c } from "mod";
import * as ns from "mod2";
import json from "./data.json" with { type: "json" };
export { b as d, c };
export * from "mod3";
export * as ns2 from "mod4";
export default function () {}
export const e = 1, f = [1, , ...g];
export class K extends Object {
	static #p = 1;
	q;
	static {
		this.q = 2;
	}
	constructor() {
		super();
		new.target;
	}
	get r() {
		return #p in this && this.#p;
	}
	set r(v) {}
	async *gen() {
		yield* 1;
		await 2;
	}
}
label: for (let i = 0; i < 1; i++) {
	if (i) continue label;
	else break label;
}
for (const k in {}) ;
for await (const v of []) ;
while (false) {}
do {} while (false);
switch (1) {
	case 1:
		break;
	default:
}
try {
	throw new Error("x");
} catch ({ message, ...rest }) {
} finally {
}
try {} catch {}
debugger;
const h = function* named() {}, i2 = async (x = 1, [y], { z }, ...w) => x;
const j = a ? b : c, l = a?.b?.(c)[d], m = `t${a}u`, n = tag`x`;
const o = { a, b: 1, [c]: 2, d() {}, get e() { return 1; }, set e(v) {}, ...rest2 };
const p2 = (a, b), q2 = !a, r2 = a++, s2 = a || b, t2 = a + b, u2 = (a = b), v2 = /re/gu, w2 = 1n, x2 = null, y2 = true;
const z2 = import("mod5"), aa = import.meta, bb = class {};
const jsx = <div a="1" b={2} {...c}><span.x/><a:b/>text{d}{/* c */}<>frag</></div>;
var [dd = 1] = [];
