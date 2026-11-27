let a: ?number;
let b: number?;
let c: !number;
let d: number!;
let e: *;
let f: Array<?>;
let g: Map<?, *>;
let h: ?(number | string);
let i: ?number[];
let j: !number[];
let k: number[]?;
let l: ??number;
let m: !?number;
let n: Array.<number>;
let o: { a: ?string, b: * };
let p: (x: ?number) => !string;
let q: [?number, number?, ...string[]];
let r: Promise<?> = s;
let t = u as ?string;
let v = w as number ? 1 : 2;
let x2: Array<number?>;
type T1 = ?number | string;
type T2 = A extends B ? ?C : *;
function f1(x?: ?number, y: * = 1): ?void {}
class C1 {
	p: ?number;
	q?: string?;
	m(): !this {
		return this;
	}
}
interface I1 {
	a: ?number;
	b(x: *): ?number;
}
let x: *= 1;
function f2(a: * = 2, b?: *) {}
