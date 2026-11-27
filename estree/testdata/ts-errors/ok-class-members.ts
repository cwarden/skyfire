class C1 { constructor() {} constructor() {} }
class C2 { get constructor() { return 1; } }
class C3 { set constructor(v) {} }
class C4 { *constructor() {} }
class C5 { declare #x: number; }
class C6 { get x(a) { return 1; } }
class C7 { set x() {} }
class C8 { set x(a, b) {} }
x = { get a(b) { return 1; }, set c() {} };
class C9 { static prototype() {} }
class C10 { static prototype = 1; }
class C11 { static "prototype"() {} }
class C12 { #constructor() {} }
class C13 { #constructor = 1; }
class C14 { @dec static { } }
class C15 { async static m() {} }
class C16 { accessor static x = 1; }
abstract class C17 { abstract abstract m(); }
class C18 { #x; m() { delete this.#x; } }
class C19 { static { return; } }
