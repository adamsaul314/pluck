#!/usr/bin/env node
// Builds the npm packages for a pluck release from GoReleaser's output:
//
//   node npm/build.mjs <version> [dist-dir] [out-dir]
//
// One package per platform (@adamsaul314/pluck-<os>-<cpu>) holds that
// platform's binary and declares os/cpu, so npm installs only the matching
// one. The main package (@adamsaul314/pluck) lists them as
// optionalDependencies and ships a small launcher that runs the installed
// binary. There is no postinstall script and nothing is downloaded.
import { chmodSync, copyFileSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const [version, dist = "dist", out = join(dist, "npm")] = process.argv.slice(2);
if (!version || version.startsWith("v")) {
  console.error("usage: node npm/build.mjs <version without v> [dist-dir] [out-dir]");
  process.exit(2);
}

const scope = "@adamsaul314";
const os = { linux: "linux", darwin: "darwin" };
const cpu = { amd64: "x64", arm64: "arm64" };
const common = {
  version,
  license: "MIT",
  homepage: "https://github.com/adamsaul314/pluck",
  repository: { type: "git", url: "git+https://github.com/adamsaul314/pluck.git" },
};

const binaries = JSON.parse(readFileSync(join(dist, "artifacts.json"), "utf8"))
  .filter((a) => a.type === "Binary" && os[a.goos] && cpu[a.goarch]);
if (binaries.length === 0) {
  console.error(`no binaries found in ${dist}/artifacts.json; run goreleaser first`);
  process.exit(1);
}

rmSync(out, { recursive: true, force: true });
const platforms = [];
for (const b of binaries) {
  const name = `${scope}/pluck-${os[b.goos]}-${cpu[b.goarch]}`;
  const dir = join(out, `pluck-${os[b.goos]}-${cpu[b.goarch]}`);
  mkdirSync(join(dir, "bin"), { recursive: true });
  copyFileSync(b.path, join(dir, "bin", "pluck"));
  chmodSync(join(dir, "bin", "pluck"), 0o755);
  writeJSON(join(dir, "package.json"), {
    name,
    ...common,
    description: `The pluck binary for ${os[b.goos]} ${cpu[b.goarch]}. Install @adamsaul314/pluck instead.`,
    os: [os[b.goos]],
    cpu: [cpu[b.goarch]],
    files: ["bin/pluck"],
    preferUnplugged: true,
  });
  platforms.push(name);
}

const main = join(out, "pluck");
mkdirSync(join(main, "bin"), { recursive: true });
writeFileSync(join(main, "bin", "pluck.js"), `#!/usr/bin/env node
// Runs the pluck binary from the platform package npm installed alongside.
const { spawnSync } = require("node:child_process");
const os = { linux: "linux", darwin: "darwin" }[process.platform];
const cpu = { x64: "x64", arm64: "arm64" }[process.arch];
let binary;
try {
  binary = require.resolve(\`${scope}/pluck-\${os}-\${cpu}/bin/pluck\`);
} catch {
  console.error(\`pluck: no binary for \${process.platform} \${process.arch}. pluck supports macOS and Linux on x64 and arm64; \` +
    "if you are on one of those, reinstall without --omit=optional.");
  process.exit(1);
}
const result = spawnSync(binary, process.argv.slice(2), { stdio: "inherit" });
if (result.error) {
  console.error(\`pluck: \${result.error.message}\`);
  process.exit(1);
}
process.exit(result.status ?? 1);
`);
chmodSync(join(main, "bin", "pluck.js"), 0o755);
copyFileSync("README.md", join(main, "README.md"));
writeJSON(join(main, "package.json"), {
  name: `${scope}/pluck`,
  ...common,
  description: "Install versioned agents, skills, commands and MCP servers for Claude Code, OpenCode and Copilot CLI",
  bin: { pluck: "bin/pluck.js" },
  files: ["bin/pluck.js", "README.md"],
  optionalDependencies: Object.fromEntries(platforms.sort().map((p) => [p, version])),
  engines: { node: ">=18" },
});

console.log(`built ${platforms.length + 1} npm packages in ${out}`);

function writeJSON(path, value) {
  writeFileSync(path, JSON.stringify(value, null, 2) + "\n");
}
