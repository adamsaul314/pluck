# Harness notes

Where each part of a package lands, how it's translated, and what to watch for. Declare the harnesses a repo uses with `pluck init --harness …` (change them later with `pluck harness add|remove`). Files shared by several harnesses are written once.

Verified against Claude Code 2.1.330, OpenCode 2.4.3 and GitHub Copilot CLI 1.0.118 (see the [real-harness checklist](real-harness-checklist.md)).

## Where things land

| Part | Claude Code | Copilot CLI | OpenCode |
|---|---|---|---|
| Skill | `.claude/skills/<name>/` (copied verbatim) | same files | same files |
| Agent | `.claude/agents/<name>.md` | same file | `.opencode/agents/<name>.md` |
| Command | `.claude/skills/<name>/SKILL.md` (a skill only the user can invoke) | same file | `.opencode/commands/<name>.md` |
| MCP server | entry in `.mcp.json` | same entry | entry in `opencode.json` (or `opencode.jsonc` if the repo already has one) |

Copilot CLI reads Claude Code's `.claude/` folders and `.mcp.json`, so declaring `copilot` adds no extra files when `claude` is declared too. OpenCode reads `.claude/skills/` as well, so skills are always shared.

## Agents

| Neutral | Claude Code / Copilot CLI | OpenCode |
|---|---|---|
| `name` | `name:` | the file name |
| `description` | `description:` | `description:`, plus `mode: subagent` |
| `tools` omitted | no `tools:` (all tools) | no `permissions:` (all tools) |
| `tools: [...]` | `tools: [...]` with Claude tool names | `permissions:` that deny everything, then allow each mapped action |

Tool words:

| Word | Claude Code / Copilot CLI | OpenCode action |
|---|---|---|
| `read` | `Read` | `read` |
| `search` | `Grep`, `Glob` | `grep`, `glob` |
| `edit` | `Edit`, `Write` | `edit` (covers write and patch) |
| `shell` | `Bash` | `shell` |
| `web` | `WebFetch`, `WebSearch` | `webfetch`, `websearch` |

Copilot CLI accepts the Claude-style tool names through its case-insensitive aliases.

For OpenCode, when an agent may `read`, pluck adds OpenCode's own `.env` protection back after the allow rules (ask before reading `*.env` and `*.env.*`, allow `*.env.example`), as OpenCode's built-in `explore` agent does. Without it, a bare "allow read" would let the agent read secrets without asking.

## Commands

Claude Code and Copilot CLI run commands as skills, so a command becomes `.claude/skills/<name>/SKILL.md` with `disable-model-invocation: true`: it runs only when the user types `/<name>`. OpenCode gets a native command file. The body is unchanged, and `$ARGUMENTS` is filled in by each harness.

## MCP servers

| Neutral | `.mcp.json` (Claude Code / Copilot CLI) | `opencode.json` (OpenCode) |
|---|---|---|
| container | `mcpServers` | `mcp.servers` |
| `type: stdio` | `type: stdio`, `command`, `args`, `env` | `type: local`, `command` as one array (command then args), `environment` |
| `type: http` | `type: http`, `url`, `headers` | `type: remote`, `url`, `headers` |
| `${VAR}` | `${VAR}` | `{env:VAR}` |
| tools | `"tools": ["*"]` added (Copilot requires it) | — |

pluck adds, updates and removes only its own entries. It creates the config file if the repo has none, and deletes it only when it's left empty *and* pluck created it.

## Known quirks and gaps

- **Copilot CLI: trusted folders.** Copilot only loads a repo's `.mcp.json` when the folder is trusted (`trustedFolders` in `~/.copilot/config.json`, or approve it when prompted).
- **Copilot CLI: slash commands are interactive.** `/command` runs in an interactive session; with `copilot -p` the text is sent as a normal prompt.
- **OpenCode: `opencode mcp list`** may show "No MCP servers configured" even when servers are set; `opencode debug config` shows what was actually loaded.
- **OpenCode: an empty `mcp` block.** If your `opencode.json` started with `"mcp": {}` (or no `mcp` key), installing and then removing a package leaves `"mcp": { "servers": {} }` behind. The same goes for `.mcp.json` starting as `{}`.
- **Harness formats change.** Each harness's translation lives in one adapter (`internal/harness/claude.go`, `opencode.go`). After a harness update, re-run the real-harness checklist.
