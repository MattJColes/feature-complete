// Checks that the tree npm resolved for the offline install is the tree
// the committed lock pins: every package at the same version and integrity.
// The image build fails on any difference, so the cache never holds a
// package the lock does not name.
"use strict";
const fs = require("node:fs");

const [lockPath, resolvedPath] = process.argv.slice(2);
const want = JSON.parse(fs.readFileSync(lockPath, "utf8")).packages;
const got = JSON.parse(fs.readFileSync(resolvedPath, "utf8")).packages;
const problems = [];
const names = new Set([...Object.keys(want), ...Object.keys(got)]);
for (const name of names) {
  if (name === "") continue;
  const w = want[name];
  const g = got[name];
  if (!w || !g) {
    problems.push(`${name}: ${w ? "missing from the resolved tree" : "not in the lock"}`);
  } else if (w.version !== g.version || w.integrity !== g.integrity) {
    problems.push(`${name}: lock ${w.version} ${w.integrity}, resolved ${g.version} ${g.integrity}`);
  }
}
if (problems.length > 0) {
  console.error("the resolved tree differs from package-lock.json:\n" + problems.join("\n"));
  process.exit(1);
}
console.log(`resolved tree matches the lock: ${names.size - 1} packages`);
