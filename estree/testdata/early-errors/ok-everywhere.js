function f() {
	"use strict";
	return new.target;
}
x = { __proto__: 1, ["__proto__"]: 2, __proto__() {} };
y = { __proto__: a, __proto__ };
({ __proto__: a, __proto__: b } = z);
({ a: (b) } = z);
[(a), b.c, ...d] = z;
({ a, ...b.c } = z);
outer: for (;;) {
	inner: for (;;) {
		if (a) continue outer;
		if (b) break inner;
		switch (c) {
			case 1:
				break;
			default:
				continue;
		}
	}
}
block: {
	break block;
}
class A {
	#a = 1;
	static #b;
	x = new.target;
	y = () => new.target;
	z = function () { return arguments; };
	static {
		new.target;
		#b in A;
	}
	get #c() { return this.#a; }
	set #c(v) {}
	m() {
		class B {
			n() { return this.#a + A.#b; }
		}
		return #a in this && this.#c;
	}
	static() {}
	get implements() {}
}
new (a?.b)();
new a()?.b;
new a.b();
tag`\01\8`;
s = "\0" + 0 + 0.5 + 0x1F + 0o7 + 0b1 + 0n + .0 + 1e3;
o = { static: 1, implements: 2, eval: 3, arguments: 4 };
o.static = o.yield;
async = 1;
label: label2: x;
function g() {
	label: x;
}
try {} catch (e) { var e; for (var e of x); }
function h() { var v; { let v; } }
{ let w; } { var w; }
