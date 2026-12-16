# Authoring packages

A **marketplace** is a plain git repository. Each **package** is a folder in it, and each **release** is a git tag. pluck reads packages straight from git; there is no index file to maintain.

## Marketplace layout

```
your-plugins/
└── plugins/
    ├── code-review/
    │   ├── pluck.yaml
    │   ├── README.md            (optional, never installed)
    │   ├── agents/
    │   │   └── reviewer.md
    │   ├── skills/
    │   │   └── review/
    │   │       ├── SKILL.md
    │   │       └── scripts/check.sh
    │   ├── commands/
    │   │   └── review-pr.md
    │   └── mcp.json
    └── test-writer/
        └── …
```

A package must contain `pluck.yaml` and at least one agent, skill, command or MCP server. Anything else is rejected when someone installs it, so a partial install never looks complete. The exceptions are `README*`, `LICENSE*` and `CHANGELOG*` at the package root, and `.gitkeep` and `.DS_Store` anywhere; these are allowed and never installed.

Hooks, LSP config and harness-specific plugin manifests are not supported.

## `pluck.yaml`

```yaml
name: code-review
description: Reviews pull requests for common issues
```

Both fields are required, and nothing else is allowed. `name` must equal the package's folder name.

## Releasing

Tag a commit `<package>-v<MAJOR.MINOR.PATCH>` and push the tag:

```sh
git tag code-review-v1.2.0
git push origin code-review-v1.2.0
```

- The tag is the only version: there is no `version` field anywhere.
- Prereleases (`code-review-v2.0.0-beta.1`) are installed only when named exactly (`pluck install code-review@2.0.0-beta.1`).
- Short versions (`-v1.2`) and build metadata (`-v1.2.0+build`) are not releases.
- **Never move a release tag.** Repos record the commit each release pointed at, and pluck refuses a tag that has moved. Publish a new version instead.

## Names

Every name (packages, agents, skills, commands, MCP servers) follows one rule, the Agent Skills naming rule: lowercase letters, digits and single hyphens, at most 64 characters, not starting or ending with a hyphen. `code-review` is fine; `Code_Review`, `-review` and `code--review` are not.

Installed names aren't prefixed with the package name, so `/review-pr` stays `/review-pr`. If two packages provide the same name, installing the second one fails with a clear error.

## Portable subset

Each part of a package uses only what **all three** harnesses support. pluck checks this when installing and rejects anything outside it (exit 2, with the file and the problem).

### Agents: `agents/<name>.md`

A named sub-agent the user can call on demand. The body is its system prompt.

```markdown
---
name: reviewer
description: Reviews code changes for quality and safety
tools: [read, search]
---
You are a careful code reviewer. Check the tests first.
```

- `name` (must match the file name) and `description` are required.
- `tools` is optional. Leave it out to allow every tool. A list is a strict allowlist, using these words:

  | Word | Means |
  |---|---|
  | `read` | read files |
  | `search` | search file contents and names |
  | `edit` | edit and create files |
  | `shell` | run shell commands |
  | `web` | fetch URLs and search the web |

  An empty list (`tools: []`) is rejected; leave the field out instead. The [harness notes](harnesses.md#agents) show what each word becomes in each harness.
- No other fields (such as `model`) are allowed, since harnesses name models differently.

### Skills: `skills/<name>/SKILL.md`

A standard [Agent Skills](https://agentskills.io) folder: `SKILL.md` plus any supporting files (`scripts/`, `references/`, …). It's copied verbatim.

```markdown
---
name: review
description: Checklist for reviewing a change. Use when asked to review code.
---
1. Read the tests first.
2. …
```

- `name` (must match the folder name) and `description` are required.
- `disable-model-invocation: true` is allowed (the skill then runs only when the user asks for it). It must be a literal `true` or `false`.
- Nothing else is allowed (`allowed-tools` is ignored by OpenCode, so it's rejected).

### Commands: `commands/<name>.md`

A slash command the user runs as `/<name>`. The name comes from the file name.

```markdown
---
description: Review a pull request
---
Review pull request $ARGUMENTS. Start with the tests.
```

- `description` is required and is the only field.
- Use `$ARGUMENTS` for whatever the user types after the command. These are rejected because they don't work the same everywhere:
  - positional `$1` or `$ARGUMENTS[0]` (`$1` means different arguments in Claude Code and OpenCode)
  - shell injection: `` !`cmd` `` or a ` ```! ` block
  - file references like `@notes.md`
- A command and a skill in the same package can't share a name.

### MCP servers: `mcp.json`

```json
{
  "mcpServers": {
    "github": {
      "type": "http",
      "url": "https://api.example.com/mcp",
      "headers": { "Authorization": "Bearer ${GITHUB_TOKEN}" }
    },
    "files": {
      "type": "stdio",
      "command": "npx",
      "args": ["-y", "@example/files-mcp", "--root", "${PROJECT_ROOT}"],
      "env": { "LOG_LEVEL": "warn" }
    }
  }
}
```

- `type` is required: `stdio` (a local command, with `command`, `args` and `env`) or `http` (a remote server, with `url` and `headers`).
- Use only plain `${VAR}` placeholders for secrets and machine-specific values. pluck translates them for each harness and never stores or asks for the values. `${VAR:-default}` and bare `$VAR` are rejected.
- No other fields are allowed.

## Testing a package before you release it

Point a scratch repo at your working copy; a local path works as a marketplace:

```sh
mkdir -p /tmp/scratch && cd /tmp/scratch && git init
pluck init --harness claude,opencode,copilot --marketplace ~/code/your-plugins
pluck install code-review@1.2.0
```

pluck reads tags, so commit and tag (locally is enough) before installing. Run `pluck install --dry-run` to see exactly what would be written.
