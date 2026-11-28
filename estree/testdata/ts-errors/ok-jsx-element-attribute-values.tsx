x = <x foo={<a />} />;
y = <x foo={(<a />)} />;
z = <x foo={<>b</>} />;
w = <x foo={/* c */<a /> /* d */} />;
v = <x foo=<a /> bar=<>c</> />;
u = <x>{<a />}{(<b />)}</x>;
t = <x foo={((<a />))} />;
