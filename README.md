# pluck

pluck installs versioned **agents, skills, slash commands and MCP servers** from a git marketplace into a repo, in the right place and format for each AI coding harness the repo uses: **Claude Code**, **OpenCode** and **GitHub Copilot CLI**.

You write each package once, in a neutral format, and tag releases in a git repo (your marketplace). In any repo, `pluck install` renders the package for every harness that repo declares and records what it wrote in a committed `pluck.lock`. Teammates who clone the repo get working agents and commands in their own harness without installing pluck.

pluck never overwrites files you've edited, and never touches files it didn't install.

## Install

```sh
brew install adamsaul314/tap/pluck   # macOS and Linux
npm install -g @adamsaul314/pluck    # any machine with Node 18+
go install github.com/adamsaul314/pluck@latest
```

These work once the first release is published. Until then, build from a clone: `git clone https://github.com/adamsaul314/pluck && cd pluck && go install .` (Go 1.27.4+).

pluck needs `git` on your `PATH`, and uses your normal git credentials (SSH keys, credential helpers) for private marketplaces. Check the install with `pluck --version`.

## Quick start

```sh
cd my-repo
pluck init --harness claude,opencode --marketplace git@github.com:you/your-plugins.git
pluck install code-review          # latest release
pluck install test-writer@1.2.0    # an exact release
pluck list
git add -A && git commit -m "Add agents with pluck"   # pluck.lock plus the files it wrote
```

Later:

```sh
pluck update               # every package to its latest release
pluck harness add copilot  # a teammate uses Copilot CLI
pluck remove test-writer
```

To publish packages, see the [authoring guide](docs/authoring.md). The [harness notes](docs/harnesses.md) explain where each part lands and what each harness supports.

## Commands

Run every command from the repo root (where `pluck.lock` lives). `install`, `update`, `remove`, `harness add` and `harness remove` accept `--dry-run`, which prints what would change and changes nothing.

| Command | What it does |
|---|---|
| `pluck init --harness <list> --marketplace <url\|path>` | Declares which harnesses the repo targets (`claude`, `copilot`, `opencode`, comma-separated; there is no default) and where packages come from. Writes `pluck.lock`. |
| `pluck install <pkg>[@<version>]` | Installs a package's latest stable release, or an exact version, for every declared harness. Prereleases install only when named. |
| `pluck update [<pkg>[@<version>]]` | Moves every package (or one) to its latest release, or one package to an exact version (downgrades included). Prints `pkg old → new` or `(up to date)`. `--force` overwrites your edits. |
| `pluck remove <pkg>` | Deletes a package's files and config entries and its lockfile entry. Works offline. `--force` deletes files you've edited. |
| `pluck list` | Shows each package's version and status: `ok`, `modified` (you edited something it installed) or `missing` (something was deleted). Works offline. |
| `pluck harness add <name>` | Renders every installed package, at its locked version, for another harness. |
| `pluck harness remove <name>` | Stops targeting a harness and deletes only what no remaining harness uses. Works offline. Refuses to remove the last harness. `--force` deletes files you've edited. |
| `pluck marketplace show` | Prints the marketplace. |
| `pluck marketplace set <url\|path>` | Changes the marketplace, only while no packages are installed. |

### Exit codes

| Code | Meaning |
|---|---|
| `0` | Success. |
| `1` | Unexpected error, including git and network failures (git's own message is shown). |
| `2` | Something you can fix: bad arguments, an unknown package or version, an invalid package, a name already taken, a file pluck doesn't manage in the way, a moved tag, a malformed config file. Nothing is changed, except during `update`, where only the blocked package is skipped and the others still update. |
| `3` | Your own edits are in the way. `update`, `remove` and `harness remove` list them; re-run with `--force` to overwrite or delete them. During `update`, other packages still update. |

## How pluck keeps your repo safe

- **Plan first, then write.** Every conflict is found before anything touches disk. If a write fails partway through, everything already changed is restored. `pluck.lock` is written last, atomically.
- **Ownership.** pluck manages exactly the files and config entries recorded in `pluck.lock`. It never modifies or deletes anything else, and never deletes the harness folders themselves (such as `.claude/skills/`).
- **Your edits.** pluck records a hash of everything it installs. A file or MCP entry you've edited is never overwritten unless you pass `--force`. Edits to files an operation wouldn't change are simply kept.
- **Shared config files.** In `.mcp.json` and `opencode.json`, pluck edits only its own server entries in place. Your comments, formatting, trailing commas, line endings and other settings stay byte-for-byte.
- **Moved tags.** If a release tag now points at a different commit than `pluck.lock` recorded, pluck refuses and explains.

## `pluck.lock`

Commit it. It records the marketplace, the declared harnesses, and for each package its version, commit, a hash of every file and MCP entry it owns, and its command names. It's written in a stable order, so diffs stay readable:

```yaml
version: 1
marketplace: git@github.com:you/your-plugins.git
harnesses:
    - claude
    - opencode
packages:
    code-review:
        version: 1.2.0
        sha: 3f9c2a…
        files:
            .claude/agents/reviewer.md: sha256:…
            .claude/skills/review-pr/SKILL.md: sha256:…
            .claude/skills/review/SKILL.md: sha256:…
            .opencode/agents/reviewer.md: sha256:…
            .opencode/commands/review-pr.md: sha256:…
        mcp:
            .mcp.json:
                github: sha256:…
            opencode.json:
                github: sha256:…
        commands:
            - review-pr
created_configs:
    - opencode.json
```

## Development

```sh
go test ./...          # testscript CLI scenarios + adapter render fixtures
golangci-lint run ./...
```

Before changing an adapter, run the [real-harness checklist](docs/real-harness-checklist.md).
