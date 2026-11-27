// Babel-specific shapes: decorators, tokens, JSX in a .js file
import { LightningElement, api, track, wire } from "lwc";
import data from "./data.json" with { type: "json" };

export default @custom class Component extends LightningElement {
	@api recordId;
	@track
	items = [];
	@wire(getRecord, { recordId: "$recordId" }) record;
	@(decorators.list[0]) handled;
	@a.b.c() static count = 0;
	@api get name() { return this._name; }
	set name(value) { this._name = value; }
	@api
	async *[Symbol.asyncIterator]() {}
	#secret = 1;
	static { init(); }
	has(o) { return #secret in o; }
}

const Anon = @dec class {};
let big = 1_000_000n + 0xFF_FFn;
function* gen() { const y = yield 1; let x = 2; return x + y; }
const t = `line\none ${big} A \x41 ${`nested ${x}`} end`;
const raw = String.raw`a\unicode ${1} b`;
const crlf = `a
b`;
const lazy = await import("./mod.js", { with: { type: "json" } });
const opt = a?.b?.[c]?.(d);
const el = (
	<div className="a &amp; b &#x1F600;" data-x='&#128512;'>
		text &copy; &#x1F600; &#128512; &unknown; &#xZZ; &abcdefghijkl; &#xD83D;
		<>
			<span>{opt}</span>
		</>
	</div>
);
export { el, Anon };
/* trailing comment */
