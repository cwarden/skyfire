import React from "react";
const App = () => (
	<div className="app" data-x='1' {...props} disabled>
		Hello &amp; welcome, {name}!
		{/* comment */}
		{}
		<Foo.Bar.Baz a={1} b=<i /> />
		<svg:rect xlink:href="#a" />
		<>
			<span>{items.map((i) => <li key={i}>{i}</li>)}</span>
		</>
		text with &nbsp; and &#169; and &#x1F600;
	</div>
);
export default App;
