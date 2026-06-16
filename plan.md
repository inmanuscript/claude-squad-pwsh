# プラン: Claude Squad を Windows / psmux 対応に移植

## Context

Claude Squad は tmux を中核に使う Go 製 TUI アプリ。tmux は Unix 専用のため Windows では動かない。
psmux（tmux 互換の Windows ネイティブ端末マルチプレクサ）を代替に使い、
Windows + PowerShell 環境でも動作するよう改修する。

ブロッカーは3点のみ:
1. `creack/pty` が Unix 専用 → `ptmx *os.File` の I/O 全体が Windows で失敗
2. シェル検出が `/bin/sh` 固定 → Windows に存在しない
3. `exec.Command("tmux", ...)` → Windows では `psmux` を呼ぶ必要がある

---

## Step 1 — `go-pty` 依存追加

**コマンド:**
```
go get github.com/aymanbagabas/go-pty@latest
```

`github.com/aymanbagabas/go-pty` は charmbracelet チームメンバー製のクロスプラットフォーム PTY ライブラリ。
Unix では `creack/pty`、Windows では ConPTY をバックエンドに持ち、統一インタフェースを提供する。

インタフェース:
```go
type Pty interface {
    io.ReadWriteCloser
    Resize(cols, rows uint16) error
    Name() string
}
```

---

## Step 2 — `session/tmux/pty.go` を `go-pty` ベースに置き換え

**ファイル:** `session/tmux/pty.go`

`PtyFactory.Start()` の戻り値を `*os.File` から `gopty.Pty` に変更する。

```go
package tmux

import (
    "os/exec"
    gopty "github.com/aymanbagabas/go-pty"
)

type PtyFactory interface {
    Start(cmd *exec.Cmd) (gopty.Pty, error)
    Close()
}

type Pty struct{}

func (pt Pty) Start(cmd *exec.Cmd) (gopty.Pty, error) {
    return gopty.Start(cmd)
}

func (pt Pty) Close() {}

func MakePtyFactory() PtyFactory {
    return Pty{}
}
```

---

## Step 3 — `session/tmux/tmux.go` の PTY 型と muxCommand 対応

**ファイル:** `session/tmux/tmux.go`

### 3a. `ptmx` フィールド型変更
```go
// Before:
ptmx *os.File

// After:
ptmx gopty.Pty
```
`"github.com/creack/pty"` import を削除、`gopty "github.com/aymanbagabas/go-pty"` を追加。

### 3b. `updateWindowSize` の修正
```go
// Before:
func (t *TmuxSession) updateWindowSize(cols, rows int) error {
    return pty.Setsize(t.ptmx, &pty.Winsize{Rows: uint16(rows), Cols: uint16(cols)})
}

// After:
func (t *TmuxSession) updateWindowSize(cols, rows int) error {
    return t.ptmx.Resize(uint16(cols), uint16(rows))
}
```

### 3c. `muxCommand()` ヘルパー追加
```go
func muxCommand() string {
    if runtime.GOOS == "windows" {
        return "psmux"
    }
    return "tmux"
}
```
ファイル内の `exec.Command("tmux", ...)` を全て `exec.Command(muxCommand(), ...)` に置換（10箇所）。
`"runtime"` を import に追加。

`gopty.Pty` は `io.ReadWriteCloser` を内包するため、`Write`, `Read`, `Close` の呼び出しは変更不要。

---

## Step 4 — `ui/terminal.go` のシェル検出修正

**ファイル:** `ui/terminal.go`（約146行目）

```go
// Before:
shell := os.Getenv("SHELL")
if shell == "" {
    shell = "/bin/sh"
}

// After:
shell := os.Getenv("SHELL")
if shell == "" {
    shell = os.Getenv("COMSPEC") // Windows: C:\Windows\System32\cmd.exe
}
if shell == "" {
    if runtime.GOOS == "windows" {
        shell = "powershell.exe"
    } else {
        shell = "/bin/sh"
    }
}
```

`"runtime"` を import に追加。

---

## Step 5 — `go mod tidy` で `creack/pty` 除去

Steps 2〜4 完了後、`creack/pty` はソースから参照されなくなる。

```
go mod tidy
```

`go.mod` / `go.sum` から `github.com/creack/pty` のエントリが削除されることを確認する。

---

## Step 6 — `session/tmux/tmux_test.go` の MockPtyFactory 更新

**ファイル:** `session/tmux/tmux_test.go`

`MockPtyFactory.Start()` の戻り値を `(gopty.Pty, error)` に変更。
`*os.File` をラップするアダプタを追加:

```go
type filePty struct{ *os.File }
func (f *filePty) Resize(cols, rows uint16) error { return nil }
func (f *filePty) Name() string                   { return f.File.Name() }
```

`MockPtyFactory.Start()` でこれを返すよう修正。

---

## Step 7 — psmux コマンド互換性の手動確認

コード変更の前後に、PowerShell 上で以下のコマンドを実行して動作を確認する:

| コマンド                                                        | 確認ポイント                     |
| --------------------------------------------------------------- | -------------------------------- |
| `psmux new-session -d -s claudesquad_test -c C:\tmp powershell` | セッション作成                   |
| `psmux has-session -t=claudesquad_test`                         | 終了コード0                      |
| `psmux set-option -t claudesquad_test history-limit 10000`      | エラーなし                       |
| `psmux set-option -t claudesquad_test mouse on`                 | エラーなし                       |
| `psmux capture-pane -p -e -J -t claudesquad_test`               | テキスト出力                     |
| `psmux ls`                                                      | `claudesquad_test:` の形式で出力 |
| `psmux kill-session -t claudesquad_test`                        | クリーンアップ                   |

特に `has-session -t=<name>` の `=` 付き exact-match 構文と、
`ls` 出力の `セッション名:` フォーマット（`CleanupSessions` が regex でパース）を要確認。

---

## 依存関係

```
Step 1 (go get go-pty)
    └── Step 2 (pty.go 置き換え)
            ├── Step 3 (tmux.go: 型変更 + muxCommand)
            │       └── Step 5 (go mod tidy)
            └── Step 6 (test mock 更新)

Step 4 (shell 検出 — 独立して実施可)
Step 7 (手動確認 — 並行して実施可)
```

---

## 検証方法

1. `go build ./...` — Windows でエラーなしにビルド
2. `go test ./session/tmux/...` — モックベーステストが通る
3. バイナリ起動 `.\claude-squad.exe` — TUI が表示される
4. 新規インスタンス作成 → psmux セッションが起動する
5. ターミナルリサイズ → 250ms 以内にペイン内容が追従する（tmux_windows.go のポーリング間隔）
6. アタッチ（キーバインド）→ 入出力が正常に流れる
7. Ctrl+Q でデタッチ → TUI に戻りパニックなし

---

## 既知リスクと対策

| リスク                                                   | 対策                                                                         |
| -------------------------------------------------------- | ---------------------------------------------------------------------------- |
| `has-session -t=name` が psmux で exact-match にならない | Step 7 で事前確認。問題時は `tmux ls` 出力をフィルタする方式に変更           |
| `capture-pane -e` の ANSI 出力フォーマット差異           | 表示上のずれは初期リリース後に対処（機能は損なわない）                       |
| ConPTY の二重ラップ（go-pty + psmux 内部）               | 問題が出た場合は Windows の `Restore()` のみ `exec.Cmd` 直接パイプに切り替え |
| `mouse on` が ConPTY 環境で誤動作                        | エラー時は警告ログのみ（既に `InfoLog` になっている）                        |