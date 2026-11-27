import React from "react";
interface Props { items: string[]; render?: <T,>(x: T) => JSX.Element }
export const List = <T,>({ items }: Props & { extra?: T }) => (
	<ul className={items.length > 0 ? "full" : "empty"}>
		{items.map((item: string, i) => <li key={i} data-index={i as number}>{item!}</li>)}
		<Generic<string> value="x" />
		<>&copy; {new Date().getFullYear()}</>
	</ul>
);
