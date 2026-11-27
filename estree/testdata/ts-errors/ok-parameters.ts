x1 = (this) => 1;
x2 = (...a, b) => 1;
x3 = (a = 1, ...b = []) => 1;
function f1(...a = []) {}
function f2(...a,) {}
x4 = (...a, ) => 1;
let [...r1,] = b;
let {...r2,} = b;
function f3(...a, b) {}
x5 = (a, ...b, c) => 1;
