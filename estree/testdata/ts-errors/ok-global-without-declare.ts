global { interface Array<T> { foo(): void } }
declare module "x" { global { interface Array<T> { foo(): void } } }
declare global { interface Array<T> { foo(): void } }
namespace N { global {} }
export global {}
global
{ x; }
