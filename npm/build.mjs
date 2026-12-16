#!/usr/bin/env node
// Builds the npm packages for a pluck release from GoReleaser's output:
//
//   node npm/build.mjs <version> [dist-dir] [out-dir]
//
// One package per platform (@adamsaul314/pluck-<os>-<cpu>) holds that
// platform's binary and declares os/cpu, so npm installs only the matching
// one. The main package (@adamsaul314/pluck) lists them as
// optionalDependencies and ships pluck.js, which runs the installed binary.
// There is no postinstall script and nothing is downloaded.
import { chmodSync, copyFileSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const repo = resolve(here, "..");
const [version, dist = join(repo, "dist"), out = join(dist, "npm")] = process.argv.slice(2);
if (!version || version.startsWith("v")) {
  fail("usage: node npm/build.mjs <version without v> [dist-dir] [out-dir]", 2);
}

const scope = "@adamsaul314";
// GoReleaser target → npm os/cpu. Every target must be built for a release.
const targets = [
  { goos: "linux", goarch: "amd64", npmOS: "linux", npmCPU: "x64" },
  { goos: "linux", goarch: "arm64", npmOS: "linux", npmCPU: "arm64" },
  { goos: "darwin", goarch: "amd64", npmOS: "darwin", npmCPU: "x64" },
  { goos: "darwin", goarch: "arm64", npmOS: "darwin", npmCPU: "arm64" },
];
const common = {
  version,
  license: "MIT",
  homepage: "https://github.com/adamsaul314/pluck",
  repository: { type: "git", url: "git+https://github.com/adamsaul314/pluck.git" },
};

const artifacts = JSON.parse(readFileSync(join(dist, "artifacts.json"), "utf8"));
rmSync(out, { recursive: true, force: true });
const platforms = targets.map((t) => {
  const binary = artifacts.find((a) => a.type === "Binary" && a.goos === t.goos && a.goarch === t.goarch);
  if (!binary) fail(`no ${t.goos}/${t.goarch} binary in ${dist}/artifacts.json; run goreleaser first`, 1);
  const pkg = `${scope}/pluck-${t.npmOS}-${t.npmCPU}`;
  const dir = join(out, `pluck-${t.npmOS}-${t.npmCPU}`);
  mkdirSync(join(dir, "bin"), { recursive: true });
  copyFileSync(resolve(repo, binary.path), join(dir, "bin", "pluck"));
  copyFileSync(join(repo, "LICENSE"), join(dir, "LICENSE"));
  chmodSync(join(dir, "bin", "pluck"), 0o755);
  writeJSON(join(dir, "package.json"), {
    name: pkg,
    ...common,
    description: `The pluck binary for ${t.npmOS} ${t.npmCPU}. Install ${scope}/pluck instead.`,
    os: [t.npmOS],
    cpu: [t.npmCPU],
    files: ["bin/pluck", "LICENSE"],
    preferUnplugged: true,
  });
  return { package: pkg, npmOS: t.npmOS, npmCPU: t.npmCPU };
});

const main = join(out, "pluck");
mkdirSync(join(main, "bin"), { recursive: true });
copyFileSync(join(here, "pluck.js"), join(main, "bin", "pluck.js"));
chmodSync(join(main, "bin", "pluck.js"), 0o755);
writeJSON(join(main, "bin", "platforms.json"), { platforms });
copyFileSync(join(repo, "README.md"), join(main, "README.md"));
copyFileSync(join(repo, "LICENSE"), join(main, "LICENSE"));
writeJSON(join(main, "package.json"), {
  name: `${scope}/pluck`,
  ...common,
  description: "Install versioned agents, skills, commands and MCP servers for Claude Code, OpenCode and Copilot CLI",
  bin: { pluck: "bin/pluck.js" },
  files: ["bin/pluck.js", "bin/platforms.json", "README.md", "LICENSE"],
  optionalDependencies: Object.fromEntries(platforms.map((p) => [p.package, version])),
  engines: { node: ">=18" },
});

console.log(`built ${platforms.length + 1} npm packages in ${out}`);

function writeJSON(path, value) {
  writeFileSync(path, JSON.stringify(value, null, 2) + "\n");
}

function fail(message, code) {
  console.error(message);
  process.exit(code);
}
