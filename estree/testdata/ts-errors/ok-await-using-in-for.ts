for (await using resource = getResource(); ;) {}
for await (using x of y) {}
for (await using x of y) {}
async function f() { for (await using r = g(); ;) {} }
function h() { for (await using r = g(); ;) {} }
