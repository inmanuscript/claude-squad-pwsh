# Claude Squad — fork for Windows / pwsh support [![CI](https://github.com/smtg-ai/claude-squad/actions/workflows/build.yml/badge.svg)](https://github.com/smtg-ai/claude-squad/actions/workflows/build.yml) [![GitHub Release](https://img.shields.io/github/v/release/smtg-ai/claude-squad)](https://github.com/smtg-ai/claude-squad/releases/latest)

> **⚠️ This is a fork of [smtg-ai/claude-squad](https://github.com/smtg-ai/claude-squad).**
>
> **Goal of this fork:** make Claude Squad run on **Windows + PowerShell** by replacing the Unix-only `tmux` dependency with **psmux** (a Windows-native tmux-compatible terminal multiplexer), and to widen agent compatibility (including **Antigravity CLI / `agy`**). All modifications are released under the same **AGPL-3.0** license as the upstream project (see [LICENSE.md](LICENSE.md)).
>
> Modifications © 2026 [inmanuscript](https://github.com/inmanuscript).
>
> **Status:** Windows + PowerShell support has landed. The PTY layer now uses the cross-platform [go-pty](https://github.com/aymanbagabas/go-pty) (ConPTY on Windows), shell detection falls back to PowerShell, and the multiplexer calls `psmux` on Windows. See [Running on Windows](#running-on-windows) below; the porting history lives in [`plan.md`](./plan.md). The fork still tracks upstream for the original Unix/tmux experience.

[Claude Squad](https://smtg-ai.github.io/claude-squad/) is a terminal app that manages multiple [Claude Code](https://github.com/anthropics/claude-code), [Codex](https://github.com/openai/codex), [Gemini](https://github.com/google-gemini/gemini-cli), Antigravity CLI (`agy`) (and other local agents including [Aider](https://github.com/Aider-AI/aider)) in separate workspaces, allowing you to work on multiple tasks simultaneously.


![Claude Squad Screenshot](assets/screenshot.png)

### Highlights
- Complete tasks in the background (including yolo / auto-accept mode!)
- Manage instances and tasks in one terminal window
- Review changes before applying them, checkout changes before pushing them
- Each task gets its own isolated git workspace, so no conflicts

<br />

https://github.com/user-attachments/assets/aef18253-e58f-4525-9032-f5a3d66c975a

<br />

### Installation

Both Homebrew and manual installation will install Claude Squad as `cs` on your system.

#### Homebrew

```bash
brew install claude-squad
ln -s "$(brew --prefix)/bin/claude-squad" "$(brew --prefix)/bin/cs"
```

#### Manual

Claude Squad can also be installed by running the following command:

```bash
curl -fsSL https://raw.githubusercontent.com/smtg-ai/claude-squad/main/install.sh | bash
```

This puts the `cs` binary in `~/.local/bin`.

To use a custom name for the binary:

```bash
curl -fsSL https://raw.githubusercontent.com/smtg-ai/claude-squad/main/install.sh | bash -s -- --name <your-binary-name>
```

### Running on Windows

This fork runs natively on **Windows + PowerShell**. Unlike upstream there is no Homebrew/`install.sh` path yet, so build from source.

**1. Install the prerequisites.** The easiest way is [Scoop](https://scoop.sh/):

```powershell
scoop install git gh psmux   # psmux is the tmux-compatible multiplexer used on Windows
```

You also need the [Go toolchain](https://go.dev/dl/) (1.25 or newer) to build, plus at least one agent CLI on your `PATH` (`claude`, `agy`, etc.).

**2. Build the binary** from the repo root:

```powershell
go build -o claude-squad.exe .
```

**3. Run it from inside a git repository** (the TUI exits with an error otherwise):

```powershell
.\claude-squad.exe            # or move claude-squad.exe somewhere on your PATH
```

Useful flags / subcommands:

```powershell
.\claude-squad.exe -p agy     # launch instances with Antigravity CLI instead of claude
.\claude-squad.exe -y         # autoyes: auto-accept agent prompts (claude / agy / gemini / aider)
.\claude-squad.exe debug      # print the resolved config path and contents
```

Notes:

- The multiplexer binary must be named `psmux` and resolvable on your `PATH` — verify with `psmux -V`.
- Config lives at `%USERPROFILE%\.claude-squad\config.json` (run `claude-squad.exe debug` to confirm).
- Terminal resizing is polled every 250 ms on Windows (tmux uses signals on Unix), so a resize takes effect within a fraction of a second rather than instantly.

### Prerequisites

Common (all platforms):

- [git](https://git-scm.com/) — required; the TUI must be launched from inside a git repository
- [gh](https://cli.github.com/) — GitHub CLI, used for pushing branches / creating PRs
- At least one agent CLI on your `PATH` (e.g. `claude`, `agy`, `codex`, `gemini`, `aider`)

Platform multiplexer:

- **macOS / Linux:** [tmux](https://github.com/tmux/tmux/wiki/Installing)
- **Windows:** [psmux](https://github.com/psmux/psmux) — a Windows-native, tmux-compatible multiplexer (see [Running on Windows](#running-on-windows))

### Usage

```
Usage:
  cs [flags]
  cs [command]

Available Commands:
  completion  Generate the autocompletion script for the specified shell
  debug       Print debug information like config paths
  help        Help about any command
  reset       Reset all stored instances
  version     Print the version number of claude-squad

Flags:
  -y, --autoyes          [experimental] If enabled, all instances will automatically accept prompts for claude code & aider
  -h, --help             help for claude-squad
  -p, --program string   Program to run in new instances (e.g. 'claude', 'agy', 'aider --model ollama_chat/gemma3:1b')
```

Run the application with:

```bash
cs
```
NOTE: The default program is `claude` and we recommend using the latest version.

<br />

<b>Using Claude Squad with other AI assistants:</b>
- For [Codex](https://github.com/openai/codex): Set your API key with `export OPENAI_API_KEY=<your_key>`
- Launch with specific assistants:
   - Codex: `cs -p "codex"`
   - Aider: `cs -p "aider ..."`
   - Gemini: `cs -p "gemini"`
   - Antigravity CLI: `cs -p "agy"`
- Make this the default, by modifying the config file (locate with `cs debug`)

<br />

#### Menu
The menu at the bottom of the screen shows available commands: 

##### Instance/Session Management
- `n` - Create a new session
- `N` - Create a new session with a prompt
- `D` - Kill (delete) the selected session
- `↑/j`, `↓/k` - Navigate between sessions

##### Actions
- `↵/o` - Attach to the selected session to reprompt
- `ctrl-q` - Detach from session
- `s` - Commit and push branch to github
- `c` - Checkout. Commits changes and pauses the session
- `r` - Resume a paused session
- `?` - Show help menu

##### Navigation
- `tab` - Switch between preview tab and diff tab
- `q` - Quit the application
- `shift-↓/↑` - scroll in diff view

### Configuration

Claude Squad stores its configuration in `~/.claude-squad/config.json`. You can find the exact path by running `cs debug`.

#### Profiles

Profiles let you define multiple named program configurations and switch between them when creating a new session. When more than one profile is defined, the session creation overlay shows a profile picker that you can navigate with `←`/`→`.

To configure profiles, add a `profiles` array to your config file and set `default_program` to the name of the profile to select by default:

```json
{
  "default_program": "claude",
  "profiles": [
    { "name": "claude", "program": "claude" },
    { "name": "codex", "program": "codex" },
    { "name": "aider", "program": "aider --model ollama_chat/gemma3:1b" }
  ]
}
```

Each profile has two fields:

| Field     | Description                                              |
|-----------|----------------------------------------------------------|
| `name`    | Display name shown in the profile picker                 |
| `program` | Shell command used to launch the agent for that profile  |

If no profiles are defined, Claude Squad uses `default_program` directly as the launch command (the default is `claude`).

### FAQs

#### Failed to start new session

If you get an error like `failed to start new session: timed out waiting for tmux session`, update the
underlying program (ex. `claude`) to the latest version.

On Windows, also confirm that `psmux` is installed and on your `PATH` (`psmux -V`); Claude Squad shells out to it in place of `tmux`.

### How It Works

1. **tmux** (or **psmux** on Windows) to create isolated terminal sessions for each agent
2. **git worktrees** to isolate codebases so each session works on its own branch
3. A simple TUI interface for easy navigation and management

### License

[AGPL-3.0](LICENSE.md)

### Star History

[![Star History Chart](https://api.star-history.com/svg?repos=smtg-ai/claude-squad&type=Date)](https://www.star-history.com/#smtg-ai/claude-squad&Date)
