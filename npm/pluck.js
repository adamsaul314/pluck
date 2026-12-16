#!/usr/bin/env node
// Runs the pluck binary from the platform package npm installed alongside
// @adamsaul314/pluck (one of its optionalDependencies).
"use strict";
const { spawnSync } = require("node:child_process");
const { platforms } = require("./platforms.json");

const platform = platforms.find((p) => p.npmOS === process.platform && p.npmCPU === process.arch);
if (!platform) {
  const supported = platforms.map((p) => `${p.npmOS}-${p.npmCPU}`).join(", ");
  console.error(`pluck: no build for ${process.platform}-${process.arch}; supported: ${supported}.`);
  process.exit(1);
}

let binary;
try {
  binary = require.resolve(`${platform.package}/bin/pluck`);
} catch (err) {
  if (err.code !== "MODULE_NOT_FOUND") throw err;
  console.error(`pluck: ${platform.package} isn't installed. Reinstall @adamsaul314/pluck without --omit=optional (or --no-optional).`);
  process.exit(1);
}

const result = spawnSync(binary, process.argv.slice(2), { stdio: "inherit" });
if (result.error) {
  console.error(`pluck: ${result.error.message}`);
  process.exit(1);
}
if (result.signal) {
  process.kill(process.pid, result.signal); // die the same way the binary did
}
process.exit(result.status ?? 1);
