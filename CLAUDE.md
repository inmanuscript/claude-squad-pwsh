# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Fork context

This is a fork of [smtg-ai/claude-squad](https://github.com/smtg-ai/claude-squad). The goal is to make the app run on **Windows + PowerShell** by replacing the Unix-only `tmux` dependency with **psmux** (a Windows-native tmux-compatible multiplexer) and to widen agent compatibility (e.g. Antigravity / `agy`). The roadmap and step-by-step porting plan live in [`plan.md`](./plan.md); the porting steps are tracked as GitHub issues (parent #9, children #1–#8). When working on the port, follow `plan.md` and keep it in sync.

The three original Windows blockers are now resolved (Steps 1–8 in `plan.md`, issues #1–#9 closed): `creack/pty` was swapped for the cross-platform [go-pty](https://github.com/aymanbagabas/go-pty) (ConPTY on Windows), shell detection falls back from `$SHELL` to `$COMSPEC`/`powershell.exe` via `defaultShell()`, and `muxCommand()` selects `psmux` over `tmux` on Windows. Keep this section and `plan.md` in sync if the port changes.

## Commands

Go toolchain (run from repo root):

```bash
go build -o claude-squad          # build (.exe on Windows)
go test ./...                     # run all tests
go test ./session/tmux/ -run TestName -v   # run a single test
go run . debug                    # print resolved config path / contents
```

CI gates that must pass (`.github/workflows/lint.yml`, `build.yml`):

- `gofmt -l .` must output nothing — **always gofmt edited Go files** before finishing.
- `golangci-lint` v1.60.1 with `--fast` (only-new-issues mode in CI).
- `go test -v ./...` across the linux/darwin/windows × amd64/arm64 matrix.

The TUI must be launched from **within a git repository** or it exits with an error. Runtime prerequisites: `tmux` (or `psmux` on Windows), `git`, and `gh`. The web/ landing page is a separate Next.js project (`cd web && npm run dev|build|lint`) deployed to GitHub Pages; it is unrelated to the Go app.

## Architecture

A Bubble Tea TUI that runs multiple AI coding agents in parallel, each in an isolated terminal multiplexer session backed by an isolated git worktree.

**Entry point — `main.go`**: Cobra CLI. The root command launches the TUI; `reset`, `debug`, `version` are subcommands; the hidden `--daemon` flag runs the background autoyes daemon. Resolves program (flag > config) and autoYes, then calls `app.Run`.

**TUI layer — `app/app.go`**: The `home` struct is a Bubble Tea model driving a discrete state machine (`stateDefault`, `stateNew`, `statePrompt`, `stateHelp`, `stateConfirm`). It owns the instance list, polls instances for updates, and dispatches keybindings. `ui/` holds the view components (list, menu, preview/diff tabs, terminal, overlay modals). `GlobalInstanceLimit` caps concurrent instances at 10.

**Session model — `session/instance.go`**: An `Instance` is one agent. It composes a `*tmux.TmuxSession` (the live terminal) and a `*git.GitWorktree` (the isolated checkout), and moves through a `Status` lifecycle: `Running` → `Ready` (awaiting input) → `Loading` → `Paused` (worktree removed, branch preserved). `session/storage.go` serializes instances to/from the persisted state JSON via the `InstanceData` DTO; `config/` manages `config.json` (incl. named `Profiles`) and app state under `~/.claude-squad/` (path from `config.GetConfigDir`).

**Multiplexer wrapper — `session/tmux/tmux.go`**: `TmuxSession` shells out to the `tmux` binary via `exec.Command` for session lifecycle (`new-session`, `has-session`, `capture-pane`, `kill-session`) and bridges a PTY (`pty.go` → `creack/pty`) for attach/detach I/O. Agent-specific behavior keys off `Program*` constants (`ProgramClaude`, `ProgramAider`, `ProgramGemini`): `HasUpdated` detects trust/confirmation prompts by scanning captured pane text, and `CheckAndHandleTrustPrompt` auto-responds (`TapEnter` for Claude, `TapDAndEnter` for Gemini). Adding a new agent means adding a constant plus its prompt-detection and response wiring.

**Git isolation — `session/git/`**: `GitWorktree` creates/removes a dedicated worktree and branch per instance (worktree.go + worktree_branch/git/ops.go); `diff.go` computes per-instance diff stats shown in the diff tab. Uses `go-git` plus direct `git` CLI calls.

**Daemon — `daemon/`**: A detached process (re)launched when autoYes is on; it loads all sessions and auto-accepts prompts. `LaunchDaemon`/`StopDaemon` manage its lifecycle via a pidfile.

## Conventions specific to this codebase

- **Platform-specific code uses build tags, not runtime branches, when the whole function differs.** See `session/tmux/tmux_unix.go` (`//go:build !windows`, SIGWINCH-driven resize) vs `tmux_windows.go` (`//go:build windows`, 250ms polling), and `daemon/daemon_unix.go` vs `daemon/daemon_windows.go`. Follow this pattern for Windows port work; use a `runtime.GOOS` branch only for small inline differences (e.g. choosing `psmux` vs `tmux`).
- **External commands and the PTY go through injectable interfaces** so they can be mocked in tests: `cmd.Executor` (`cmd/cmd.go`, wraps `exec.Cmd.Run/Output`) and `tmux.PtyFactory` (`session/tmux/pty.go`). Construct sessions with `NewTmuxSessionWithDeps(...)` in tests; production uses `MakeExecutor()` / `MakePtyFactory()`. When touching tmux/exec code, preserve this seam and update the mocks in `tmux_test.go`.
- psmux/tmux session names are sanitized (`sanitizeName`); `has-session -t=<name>` relies on exact-match `=` syntax and `CleanupSessions` regex-parses `tmux ls` output (`name:` format) — both are compatibility-sensitive points called out in `plan.md` Step 7.
- Upstream module path is `claude-squad`; internal imports are `claude-squad/<pkg>`.
