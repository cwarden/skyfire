#!/usr/bin/env node
"use strict";
'use\x20strict';
("not a directive");
// Unicode: héllo 𝒳 — "ünïcode"
const s1 = "a\nb\u{1F600}", s2 = 'it\'s', s3 = `x\`y${1 + 2}z${`nested ${3}`}`;
const tagged = String.raw`a\unicode${1}b`;
const n = [0, 1.5, .5, 5., 0x1F, 0o17, 0b101, 1e10, 1_000_000, 10n, 0xFFn];
const re = [/a[/]b/g, /\d+/u, /(?<name>x)/v];
let a, b, c, d, e;
a = b ? c : d ? e : a;
a ||= b; a &&= c; a ??= d; a **= 2; a >>>= 1;
a = (b, c), (d, e);
a = ((b));
a = -(-b) + +c - ~d * !e / typeof a % void 0;
a = b?.c?.[d]?.(e).f;
a = (b?.c).d;
a = new (b.c)(d);
a = new b.c.d;
a = new new b()();
label: { break label; }
outer: for (;;) { inner: while (true) { continue outer; } }
for (const [k, v] of Object.entries({})) {}
for (var i = 0, j = 10; i < j; i++, j--) {}
for (x in y) ;
async function* gen() { for await (const x of y) yield x; yield; yield* z; await 1; }
function f(a = 1, { b, c: [d] = [] } = {}, ...rest) { return arguments; }
const arrows = [() => {}, x => x, async x => x, async (x, y) => ({ x }), (a, b = 2, ...c) => a];
const obj = { __proto__: null, "quoted": 1, 42: 2, [computed]: 3, method() {}, *gen() {}, async am() {}, get x() { return 1; }, set x(v) {}, async *agen() {} };
class A extends (B, C) {
	static #count = 0;
	#priv;
	static { A.#count++; }
	constructor(...args) { super(...args); this.#priv = new.target; }
	static async *[Symbol.iterator]() {}
	get #x() { return 1; }
	set #x(v) {}
	'string key'() {}
	42() {}
	static static() {}
	get get() {}
	set set(v) {}
	async async() {}
	has(o) { return #priv in o; }
}
const C2 = class Named { };
if (a) b(); else if (c) d(); else { e(); }
switch (a) { case 1: case 2: b(); break; default: c(); }
try { throw new Error("x"); } catch { } finally { }
do a++; while (a < 10)
x = function () { return this; };
debugger
/* trailing
 block */
