declare function dec(...args: unknown[]): any;
class A {
	@dec #field = 1;
	@dec
	#method(): void {}
	@dec static #s: number;
	@dec get #g() { return 1; }
	@dec set #g(v) {}
	@dec accessor #a = 1;
	@dec() static accessor #b: string;
}
