enum E1 { #a }
namespace N1 { export default 1; import x from 'y'; export * from 'z'; export { x }; }
type T1 = import(x);
type T2 = [a: ...string];
interface I1 { [k?: string]: number }
interface I2 { [...k: string[]]: number }
