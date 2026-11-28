#!/usr/bin/env node
// Prints the tree that @html-eslint/parser's parseForESLint produces for each
// input file, as JSON, so the Go output of the eshtml package can be
// compared with it.
//
// Usage:
//
//	ESHTML_NODE_MODULES=/path/to/node_modules node dump-html.js \
//		[--out DIR] [--root DIR] [--list FILE] file...
//
// ESHTML_NODE_MODULES (or --modules DIR) names a node_modules directory that
// contains @html-eslint/parser, such as the node_modules of
// @salesforce/plugin-code-analyzer. The reference version is
// @html-eslint/parser 0.34.0 with es-html-parser 1.0.0-alpha.8.
//
// As ESLint does, a byte order mark is removed before the text is parsed.
// No parser options are passed, as Salesforce Code Analyzer passes none
// that the parser reads.
//
// The output is {"ast": <Program>} or, when the parser throws,
// {"error": {"message": <message>}}. With --out, the JSON for each input
// file is written to DIR/<path>.json, where <path> is the input path
// relative to --root (default: the current directory). --list names a file
// with one input path per line. Without --out, the JSON for a single input
// file is written to standard output.
"use strict";

const fs = require("fs");
const path = require("path");

const args = process.argv.slice(2);
let modules = process.env.ESHTML_NODE_MODULES || "";
let out = "";
let root = ".";
const files = [];
for (let i = 0; i < args.length; i++) {
	switch (args[i]) {
		case "--modules":
			modules = args[++i];
			break;
		case "--out":
			out = args[++i];
			break;
		case "--root":
			root = args[++i];
			break;
		case "--list":
			for (const line of fs.readFileSync(args[++i], "utf8").split("\n")) {
				if (line.trim() !== "") {
					files.push(line.trim());
				}
			}
			break;
		default:
			files.push(args[i]);
	}
}
if (!modules) {
	console.error("set ESHTML_NODE_MODULES or --modules");
	process.exit(2);
}
const { parseForESLint } = require(path.join(path.resolve(modules), "@html-eslint/parser"));

function dump(file) {
	const text = fs.readFileSync(file, "utf8").replace(/^﻿/, "");
	try {
		return JSON.stringify({ ast: parseForESLint(text).ast });
	} catch (e) {
		return JSON.stringify({ error: { message: e.message } });
	}
}

if (!out) {
	if (files.length !== 1) {
		console.error("give one file, or --out");
		process.exit(2);
	}
	process.stdout.write(dump(files[0]) + "\n");
} else {
	for (const file of files) {
		const target = path.join(out, path.relative(root, path.resolve(file)) + ".json");
		fs.mkdirSync(path.dirname(target), { recursive: true });
		fs.writeFileSync(target, dump(file) + "\n");
	}
}
