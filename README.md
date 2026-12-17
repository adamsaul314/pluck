<div align="center">

# pluck

**Write your AI agents once. Install them for every coding harness.**

[![Release](https://img.shields.io/github/v/release/adamsaul314/pluck?sort=semver&color=4c1)](https://github.com/adamsaul314/pluck/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)
[![Go](https://img.shields.io/github/go-mod/go-version/adamsaul314/pluck?logo=go&logoColor=white)](go.mod)
![Platforms](https://img.shields.io/badge/platforms-macOS%20%7C%20Linux-lightgrey)

</div>

pluck installs versioned **agents, skills, slash commands and MCP servers** from a git repo into your project, in the right place and format for **Claude Code**, **OpenCode** and **GitHub Copilot CLI**.

Package them once, tag a release, and `pluck install` puts each piece where every harness your team uses will find it. pluck also records what it installed so updates are safe and repeatable.

```mermaid
flowchart LR
    M["📦 Your marketplace<br/>a git repo of packages"] -->|pluck install| P(("pluck"))
    P --> C["Claude Code<br/>.claude/ + .mcp.json"]
    P --> G["Copilot CLI<br/>.claude/ + .mcp.json"]
    P --> O["OpenCode<br/>.opencode/ + opencode.json"]
```

## Why pluck?

- **One source, three harnesses.** Write an agent or command once in a neutral format; pluck translates it into each harness's own format, from tool names and frontmatter down to MCP config.
- **Versioned like code.** Packages are released with git tags, and every repo pins exact versions in a committed `pluck.lock`.
- **Your edits are safe.** pluck never overwrites a file you've changed, never touches files it didn't install, and edits your `.mcp.json` without disturbing a single comment.
- **Teammates need nothing.** The installed files are committed, so anyone who clones the repo gets the agents in their own harness, without installing pluck.

### What it installs

| | Claude Code | Copilot CLI | OpenCode |
|---|:---:|:---:|:---:|
| **Agents** (sub-agents you call on demand) | ✅ | ✅ | ✅ |
| **Skills** (Agent Skills folders) | ✅ | ✅ | ✅ |
| **Slash commands** (`/review-pr …`) | ✅ | ✅ | ✅ |
| **MCP servers** (stdio and http) | ✅ | ✅ | ✅ |

Each harness gets its own native files. [Harness notes](docs/harnesses.md) show exactly where everything lands.

## Install

```sh
brew install adamsaul314/tap/pluck
```

Or, with Go 1.27.4+: `go install github.com/adamsaul314/pluck@latest`. Prebuilt binaries for macOS and Linux (amd64 and arm64) are on the [releases page](https://github.com/adamsaul314/pluck/releases).

pluck needs `git`, and uses your normal git credentials, so private marketplaces just work.

## Quick start

**1. Point your repo at a marketplace** and say which harnesses your team uses:

```sh
cd my-project
pluck init --harness claude,opencode --marketplace git@github.com:you/agents.git
```

**2. Preview, then install a package:**

```console
$ pluck install --dry-run code-review
would install code-review 1.0.0:
  write .claude/agents/reviewer.md
  write .claude/skills/review-pr/SKILL.md
  write .claude/skills/review/SKILL.md
  write .opencode/agents/reviewer.md
  write .opencode/commands/review-pr.md
  set server github in .mcp.json
  set server github in opencode.json

$ pluck install code-review
```

**3. Commit it**, so the whole team gets it:

```sh
git add -A && git commit -m "Add code-review agents"
```

**4. Keep it up to date:**

```console
$ pluck list
PACKAGE      VERSION  STATUS
code-review  1.0.0    ok

$ pluck update
code-review 1.0.0 → 1.1.0
```

Did someone on the team start using Copilot CLI? Run `pluck harness add copilot`.

## Commands

Run pluck from the root of your repo, where `pluck.lock` lives.

**Packages**

| Command | |
|---|---|
| `pluck install <pkg>[@<version>]` | Install the latest release, or an exact version, for every declared harness. |
| `pluck update [<pkg>[@<version>]]` | Update everything (or one package) to its latest release, or move to an exact version. |
| `pluck remove <pkg>` | Remove a package's files and config entries. |
| `pluck list` | Show each package's version and status: **ok**, **modified** (you edited something) or **missing**. |

**Harnesses and marketplace**

| Command | |
|---|---|
| `pluck init --harness <list> --marketplace <url\|path>` | Set up a repo. Harnesses are `claude`, `copilot`, `opencode`, comma-separated. |
| `pluck harness add <name>` | Install every package for another harness, at the versions you already have. |
| `pluck harness remove <name>` | Stop targeting a harness, deleting only what no other harness uses. |
| `pluck marketplace show` / `set <url\|path>` | Show or change where packages come from. |

**Flags:** `--dry-run` shows what would change without changing anything (on `install`, `update`, `remove`, `harness add`, `harness remove`). `--force` overwrites or deletes files you've edited (on `update`, `remove`, `harness remove`). `list`, `remove` and `harness remove` work offline.

<details>
<summary><b>Exit codes</b></summary>

| Code | Meaning |
|---|---|
| `0` | Success. |
| `1` | Something unexpected, including git and network failures (git's own message is shown). |
| `2` | Something you can fix: a typo in a package or version, an invalid package, a name that's already taken, a file pluck doesn't manage in the way, a moved release tag, a malformed config file. Nothing is changed; during `update`, only the blocked package is skipped. |
| `3` | Your own edits are in the way. pluck lists them; re-run with `--force` to overwrite them. During `update`, other packages still update. |

</details>

## Your repo stays yours

pluck is careful by design:

- 🛡️ **Plans before it writes.** Every conflict is found before anything touches disk. If a write fails partway, everything is put back, and `pluck.lock` is only written at the end.
- ✋ **Touches only what it installed.** Files and config entries pluck didn't create are never modified or deleted.
- ✏️ **Keeps your edits.** pluck records a hash of everything it installs. Edited files are reported as `modified` and never overwritten without `--force`.
- 🧩 **Edits shared config surgically.** In `.mcp.json` and `opencode.json`, pluck changes only its own servers. Your comments, formatting and settings stay byte-for-byte.
- 🔒 **Pins exact commits.** If someone moves a release tag after you installed it, pluck refuses and tells you.

<details>
<summary><b>What's in <code>pluck.lock</code>?</b></summary>

Commit it. It records where packages come from, which harnesses the repo targets, and, for each package, its version, commit, a hash of every file and MCP entry it owns, and its command names. It's always written in the same order, so diffs stay readable.

```yaml
version: 1
marketplace: git@github.com:you/agents.git
harnesses:
    - claude
    - opencode
packages:
    code-review:
        version: 1.1.0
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

</details>

## Publish your own packages

A marketplace is just a git repo. Each package is a folder, and each release is a tag:

```
agents/                      ← your marketplace repo
└── plugins/
    └── code-review/
        ├── pluck.yaml       name + description
        ├── agents/reviewer.md
        ├── skills/review/SKILL.md
        ├── commands/review-pr.md
        └── mcp.json
```

```sh
git tag code-review-v1.0.0 && git push --tags
```

An agent looks like this. `tools` uses a small neutral vocabulary (`read`, `search`, `edit`, `shell`, `web`) that pluck maps to each harness's own tools:

```markdown
---
name: reviewer
description: Reviews code changes for quality and safety
tools: [read, search]
---
You are a careful code reviewer. Check the tests first.
```

The **[authoring guide](docs/authoring.md)** covers every format and the rules that keep packages portable.

## Documentation

- 📝 **[Authoring guide](docs/authoring.md)**: write and release packages
- 🔀 **[Harness notes](docs/harnesses.md)**: where each part lands, translation tables, known quirks
- ✅ **[Real-harness checklist](docs/real-harness-checklist.md)**: verify an adapter in the real harnesses
- 🚀 **[Releasing](RELEASING.md)**: how pluck itself is released

## Contributing

```sh
go test ./...            # CLI scenarios and adapter render fixtures
golangci-lint run ./...
```

Before changing how a harness is rendered, run the [real-harness checklist](docs/real-harness-checklist.md). Issues and ideas are welcome in [GitHub Issues](https://github.com/adamsaul314/pluck/issues).

## License

[MIT](LICENSE) © Adam Saul
