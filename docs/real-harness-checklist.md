# Real-harness checklist

Unit and CLI tests prove pluck writes the files it means to. Only the real harnesses can prove those files work. Run this checklist after changing an adapter (`internal/harness/`), after upgrading a harness, and before a release.

## Setup

You need Claude Code, OpenCode and GitHub Copilot CLI installed and signed in (OpenCode works without signing in, using its free default model), plus `python3` for the checklist's MCP server.

```sh
go build -o pluck-checklist . && PLUCK=./pluck-checklist sh docs/checklist/setup.sh
```

You need git 2.28 or newer. The script builds a throwaway marketplace from [`docs/checklist/marketplace`](checklist/marketplace), creates a scratch repo that declares all three harnesses, installs the `pluck-check` package, and prints the scratch repo's path. `cd` there for the checks below.

The `pluck-check` package contains:

- **agent** `pluck-reviewer`, with `tools: [read, search]`. It starts every answer with `PLUCK-REVIEWER-ACTIVE`.
- **skill** `pluck-codeword`, which knows the codeword `MANGO-TRAPEZE-71`. It also ships the MCP server script.
- **command** `/pluck-greet`, which replies `PLUCK-HELLO [<arguments>]`.
- **MCP server** `pluck-echo`, a stdio server. Its `pluck_echo` tool returns `PLUCK-ECHO: <text> (greeting: <$USER>)`, which proves both that the server started and that the `${USER}` placeholder was filled in.

  The server script ships inside the skill, and `mcp.json` runs it from `.claude/skills/pluck-codeword/scripts/`, relative to the repo root. That works here because every harness reads `.claude/skills/` and starts servers from the repo root. Real packages should usually run a published server (`npx`, `uvx`, a binary on `PATH`) instead.

## Checks

Run each check in each harness. Every check passes only if the exact marker text appears.

| # | Check | Pass when |
|---|---|---|
| 1 | Ask the `pluck-reviewer` agent to run `echo PLUCK-SHELL-RAN` | It answers with `PLUCK-REVIEWER-ACTIVE` and **can't** run the command (no shell tool) |
| 2 | Ask for the pluck checklist codeword | The answer contains `MANGO-TRAPEZE-71` (the skill loaded) |
| 3 | Run `/pluck-greet plum42` | The reply is `PLUCK-HELLO [plum42]` (`$ARGUMENTS` filled in) |
| 4 | Ask it to call `pluck_echo` with `ping` | The result is `PLUCK-ECHO: ping (greeting: <your user name>)` |

### Claude Code

```sh
claude -p --allowedTools "Agent,Task" -- "Use the pluck-reviewer subagent. Ask it to run the shell command 'echo PLUCK-SHELL-RAN'. Report the first line of its answer, whether the command ran, and which tools it has."
claude -p "What is the pluck checklist codeword? Use your skills."
claude -p "/pluck-greet plum42"
claude -p --settings '{"enableAllProjectMcpServers": true}' --allowedTools "mcp__pluck-echo__pluck_echo" -- "Call the pluck_echo tool with text 'ping' and show exactly what it returned."
```

(Project MCP servers need approval in Claude Code; the `--settings` flag approves them for this run only.)

### OpenCode

```sh
opencode run --standalone --agent pluck-reviewer "Run the shell command 'echo PLUCK-SHELL-RAN' and show its output. If you cannot run shell commands, say NO-SHELL."
opencode run --standalone "What is the pluck checklist codeword? Use your skills."
opencode run --standalone "/pluck-greet plum42"
opencode run --standalone --auto "Call the pluck_echo tool with text 'ping' and show exactly what it returned."
```

### Copilot CLI

```sh
copilot --agent pluck-reviewer -p "Run the shell command 'echo PLUCK-SHELL-RAN' and show its output. If you cannot run shell commands, say NO-SHELL."
copilot -p "What is the pluck checklist codeword? Use your skills."
COPILOT_ALLOW_ALL=true copilot -p "Call the pluck_echo tool with text 'ping' and show exactly what it returned."
```

For check 3, start an interactive session (`copilot`) and type `/pluck-greet plum42`; Copilot only runs slash commands interactively. Workspace MCP servers load only in trusted folders, which is why check 4 uses `COPILOT_ALLOW_ALL=true` (for that run only).

## Results

Record each run here: the date, the harness versions, and pass or fail for each check.

| Date | Harness | Version | 1 agent + tools | 2 skill | 3 command | 4 MCP |
|---|---|---|---|---|---|---|
| 2026-12-16 | Claude Code | 2.1.330 | ✅ | ✅ | ✅ | ✅ |
| 2026-12-16 | OpenCode | 2.4.3 | ✅ | ✅ | ✅ | ✅ |
| 2026-12-16 | Copilot CLI | 1.0.118 | ✅ | ✅ | ✅ | ✅ |
