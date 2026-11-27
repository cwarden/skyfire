@Component({ selector: "app" })
export class AppComponent {
	@Input() name: string;
	@Output() change = new EventEmitter<string>();
	@HostListener("click", ["$event"]) onClick(e: Event) {}
	constructor(@Inject(TOKEN) private readonly svc: Service, @Optional() other?: Other) {}
	accessor value = 1;
	static accessor other: number;
	declare readonly field: string;
	static { init(); }
	override method(): void {}
}
const C = @dec class {};
export default @dec class D {}
await using res = getResource();
using r2 = get();
function f(this: void) {}
class E { @(foo.bar()) m() {} @a.b.c p; }
