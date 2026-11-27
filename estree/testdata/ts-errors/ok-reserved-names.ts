let let = 1;
function* g() { let yield; }
async function f() { let await; }
async function await() {}
x = function* yield() {};
async function h() { x = async function await() {}; }
for (async of x);
