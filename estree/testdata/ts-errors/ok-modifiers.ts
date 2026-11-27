interface I {
	readonly a: string;
	readonly [k: string]: any;
}
type T<in out X> = X;
abstract class C<in X> {
	static [k: string]: any;
	private readonly x = 1;
	protected static y?: number;
	declare z: string;
	abstract w: number;
	accessor v = 1;
	constructor(public a: number, private readonly b?: string) {
		this.c = a;
	}
	abstract m(): void;
	@dec n(@dec p: number) {}
	override o() {}
}
declare function f(): void;
declare const c = 1;
declare let d: number;
let e!: number;
using u = g();
for (const k in obj);
for (a.b of c);
namespace N {}
declare module "m";
declare global {}
let h = f<T>;
let i = (f<T>).name;
type U = (() => void) | A;
