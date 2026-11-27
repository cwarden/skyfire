type T = typeof this;
type U = typeof this.x;
type V = import("x", { with: { "resolution-mode": "import" } });
function f(this, this) {}
function g(a, this: Window) {}
function h(...a?) {}
class C { override constructor() {} }
import { type as } from "x";
import { type as as as } from "x";
export { type as } from "x";
export { type as as b } from "x";
x = new C<T>;
y = tag`\u{110000}`;
z = tag`\01`;
w = tag`\u{}`;
export export * from "y";
