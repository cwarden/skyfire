namespace Foo { 'use strict'; }
module Bar { 'use strict'; x; }
namespace A.B { 'a'; 'b'; c; 'd'; }
namespace C { namespace D { 'use strict'; } }
declare namespace E { 'use strict'; }
namespace F { x; 'use strict'; }
namespace G { ('use strict'); }
declare module 'x' { 'use strict'; }
declare global { 'use strict'; }
