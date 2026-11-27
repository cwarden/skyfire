// TypeScript syntax sample for ESTree comparisons
import type { A } from "./a";
import { type B, C } from "./b";
import D = require("d");
import E = D.E;
export type { A };
export * as ns from "./c";
export type * from "./types";

enum Color { Red, Green = "g", Blue = Green.length }
const enum Flags { None = 0, A = 1 << 0, B = 1 << 1 }
declare enum Ambient { X }

namespace Outer.Inner {
	export const value = 1;
	export function f(): void {}
}
declare module "mod" {
	export interface I { x: number }
	export default function g(): void;
}
declare global {
	interface Window { custom: string }
}

interface Shape<T extends object = {}> extends Base<T>, Other {
	readonly kind: "shape";
	area(): number;
	new (x: number): Shape<T>;
	(y: string): void;
	[key: string]: unknown;
	method?<U>(this: Shape<T>, u: U): U;
	get size(): number;
	set size(v: number);
}

type Union = | "a" | "b" | 1 | -1 | 1n | true | null | undefined | void | never;
type Fn = (a: number, b?: string, ...rest: boolean[]) => void;
type Ctor = new <T>(x: T) => T;
type Cond<T> = T extends string ? "s" : T extends number ? "n" : never;
type Inf<T> = T extends Promise<infer U> ? U : T;
type Mapped<T> = { -readonly [K in keyof T]+?: T[K] };
type Remap<T> = { [K in keyof T as `get${Capitalize<string & K>}`]: () => T[K] };
type Tuple = [x: number, y?: string, ...rest: boolean[]];
type Idx = Shape<{}>["kind"];
type Q = typeof import("./x");
type Pred = (x: unknown) => x is string;
type Assert = (x: unknown) => asserts x is string;
type Templ = `prefix-${string}-suffix`;
type Paren = (string | number)[];
type Obj = { a: 1, b: 2; c(): void };

abstract class Animal<T> extends Base<T> implements Shape<T> {
	private readonly id: number = 0;
	protected name?: string;
	public static count: number;
	declare kind: "shape";
	abstract area(): number;
	accessor tag = "";
	override toString(): string { return ""; }
	constructor(public readonly x: number, private y?: string) {
		super();
	}
	get size(): number { return 1; }
	set size(v: number) {}
	method<U>(this: Animal<T>, u: U): U { return u; }
	overload(a: string): void;
	overload(a: number): void;
	overload(a: any): void {}
	[key: string]: any;
}

function generic<const T extends readonly unknown[]>(x: T): T { return x; }
function assertIsString(x: unknown): asserts x is string {}
function declared(a: number): number;
function declared(a: any) { return a; }

let a1 = <string>someValue;
let a2 = someValue as unknown as number;
let a3 = someValue!;
let a4 = obj?.prop!.deep;
let a5 = fn<string>("x");
let a6 = new Map<string, number>();
let a7 = value satisfies Shape<{}>;
let a8 = generic<[1, 2]>;
let a9 = tagged<number>`t${1}`;
let a10: Array<Array<number>> = [];
let a11 = (x: number): number => x * 2;
let a12 = async <T,>(x: T): Promise<T> => x;
let a13!: number;
const a14 = { method<T>(x: T): T { return x; } };
for (const x of [] as number[]) {}
try {} catch (e: unknown) {}
export default class {}
export = Animal;
