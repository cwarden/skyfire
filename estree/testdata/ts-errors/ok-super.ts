super();
x = super.y;
class C1 { constructor() { super(); } }
class C2 { m() { super(); } }
function f() { super.x; }
class C3 { static m() { super(); } }
class C4 { constructor() { function f() { super(); } } }
class C5 { x = super(); }
