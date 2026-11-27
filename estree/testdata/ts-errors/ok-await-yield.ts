async (a = await 1) => 1;
function* g1() { (a = yield) => 1; }
async function f1() { (a = await 1) => 1; }
function f2(a = await 1) {}
async function f3(a = await 1) {}
function* g2(a = yield) {}
function f4() { yield 1; }
function f5() { for await (x of y); }
