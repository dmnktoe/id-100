#!/usr/bin/env node

// Fails when a built asset outgrows its budget. Tracing and session replay once
// doubled the script without anyone noticing; the budget leaves room to grow.

const fs = require("fs");
const path = require("path");

const BUDGETS_KB = { "main.js": 300, "main.css": 60 };

const staticDir = path.join(__dirname, "../web/static");
const manifest = JSON.parse(fs.readFileSync(path.join(staticDir, "manifest.json"), "utf8"));

let overBudget = false;
console.log("### Bundle size\n");
console.log("| Asset | Size | Budget |");
console.log("| --- | --- | --- |");

for (const [asset, budget] of Object.entries(BUDGETS_KB)) {
  const file = path.join(staticDir, manifest[asset].replace(/^\/static\//, ""));
  const sizeKB = fs.statSync(file).size / 1000;
  const verdict = sizeKB > budget ? " (over budget)" : "";
  console.log(`| ${path.basename(file)} | ${sizeKB.toFixed(1)} kB${verdict} | ${budget} kB |`);
  if (sizeKB > budget) overBudget = true;
}

if (overBudget) {
  console.error("\nA built asset is over its budget, see scripts/check-bundle.js.");
  process.exit(1);
}
