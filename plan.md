# プラン: Claude Squad を Windows / psmux 対応に移植

## Status (updated)

| Step | 状態 | 備考 |
|------|------|------|
| 1 | ✅ 完了 | go-pty v0.2.3 追加。ただし v0.2.3 は Go 1.25 を要求するため go directive を 1.23.0→1.25.0 に上げた |
| 2 | ✅ 完了 | pty.go を go-pty ベースに書き換え。**plan.md 当初の想定 API と実際が異なり**、下記 Step 2 のコードは実際の v0.2.3 API に合わせて修正済み |
| 3a/3b | ✅ 完了 | ptmx フィールド型と updateWindowSize を Step 2 に伴うコンパイル要件として同時に実施 |
| 3c | ✅ 完了 | `muxCommand()` ヘルパー追加。`session/tmux/tmux.go` 内の `exec.Command("tmux", ...)` 11箇所(※plan.md は10箇所と記載していたが実際は11)を `exec.Command(muxCommand(), ...)` に一括置換。テストのアサーションも `muxCommand()` を使うよう修正し Unix/Windows 両対応 |
| 4 | ✅ 完了 | ui/terminal.go のシェル検出を `defaultShell()` に抽出。SHELL 未設定時は Windows→`powershell.exe`、Unix→`/bin/sh`。テスト追加。config の HOME→USERPROFILE 問題はコミット `22740b8` で既に解決済み |
| 5 | ✅ 完了 | go mod tidy 実施。ただし **creack/pty は go-pty 自体の依存として `// indirect` で残る** (完全削除不可) |
| 6 | ✅ 完了 | tmux_test.go と ui の両 MockPtyFactory を更新。モックアダプタは Plan 想定より多いメソッドが必要 |
| 7 | ✅ 完了 | psmux 3.3.6 (scoop) で全コマンド手動確認済み。`has-session -t=` の exact-match、`ls` の `name:` フォーマット（`CleanupSessions` regex 互換）を実証 |
| 8 | ✅ 完了 | agy 1.0.8 を実機調査しプロンプト文字列を確定。トラスト=`Do you trust the contents of this project?`(→`TapEnter`)、ツール許可=`Do you want to proceed?`(デフォルト「1. Yes」→ autoYes の `TapEnter` で承認)。8a〜8f 実装＋テスト追加 |

Step 1+2 を同時に進めた理由: `go mod tidy` が未使用依存を削除するため、Step 1 単独では go-pty が go.mod に定着しない。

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

> **⚠️ API 修正:** 当初の計量では `gopty.Start(cmd)` と `Resize(cols, rows uint16)` を想定していたが、
> 実際の go-pty v0.2.3 は `gopty.New()` → `p.Command(name, args)` → `cmd.Start()` のフローで、
> `Resize(width int, height int)` が `int` 型。以下は実際の API に合わせた実装。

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
	p, err := gopty.New()
	if err != nil {
		return nil, err
	}
	gc := p.Command(cmd.Path, cmd.Args[1:]...)
	gc.Env = cmd.Env
	gc.Dir = cmd.Dir
	gc.SysProcAttr = cmd.SysProcAttr
	if err := gc.Start(); err != nil {
		_ = p.Close()
		return nil, err
	}
	return p, nil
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
	return t.ptmx.Resize(cols, rows)
}
```
> **注意:** `Resize(width int, height int)` で `int` 型。`cols→width`, `rows→height` の対応。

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

## Step 5 — `go mod tidy` で依存整理

> **⚠️ 修正:** creack/pty は **完全には削除されない**。go-pty 自体が(Unix バックエンドとして)creack/pty に依存するため、`// indirect` として go.mod に残る。Step 5 の完了条件は「creack/pty が直接依存ではなくなる」に読み替える。

Steps 2〜4 完了後、`go mod tidy` を実施。

```
go mod tidy
```

- `go.mod` の `require` ブロックで `creack/pty` が `// indirect` に移動することを確認
- `go-pty` が直接依存として残ることを確認
- ついでにアップストリームの stale エントリ(go-git/go-git/v5 他)も整理される

---

## Step 6 — モック PTY ファクトリの更新

> **⚠️ 修正:** go-pty v0.2.3 の `Pty` interface は `ReadWriteCloser + Name + Command + CommandContext + Resize + Fd`。
> 単純な `Resize/Name` だけのアダプタでは足りない。また **2箇所** (`session/tmux/tmux_test.go` と `ui/preview_test.go`) に MockPtyFactory があるため両方を更新する。

**ファイル:** `session/tmux/tmux_test.go`, `ui/preview_test.go`

`MockPtyFactory.Start()` の戻り値を `(gopty.Pty, error)` に変更。
`*os.File` をラップするアダプタを追加:

```go
type mockPty struct{ *os.File }

func (m *mockPty) Command(name string, args ...string) *gopty.Cmd                  { return nil }
func (m *mockPty) CommandContext(ctx context.Context, name string, args ...string) *gopty.Cmd {
	return nil
}
func (m *mockPty) Resize(width int, height int) error { return nil }
```

> `Name()` と `Fd()` は `*os.File` の埋め込みで自動的に満たされる。

**Windows 対策:** モックは `t.TempDir()` ではなく独自の一時ディレクトリ(`os.MkdirTemp`)を持ち、`t.Cleanup` で「ファイルを閉じてからディレクトリ削除」を行う。Windows ではオープン中のファイルを削除できないため、この順序制御が必須。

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

## Step 8 — AntigravityCLI (agy) 対応（Gemini CLI 後継）

Gemini CLI が将来廃止される見込みのため、後継ツール agy（AntigravityCLI）をサポートする。
agy は `agy` コマンドで起動する Google 製のターミナル AI コーディングアシスタント。

### 8a. プログラム定数追加

**ファイル:** `session/tmux/tmux.go`

```go
const ProgramAgy = "agy"
```

### 8b. `HasUpdated()` のプロンプト検出追加

**ファイル:** `session/tmux/tmux.go`（`HasUpdated()` 関数内）

```go
} else if strings.HasPrefix(t.program, ProgramAgy) {
    // agy's tool-permission dialog defaults to "1. Yes", so an Enter accepts it.
    hasPrompt = strings.Contains(content, "Do you want to proceed?")
}
```

> **調査結果（agy 1.0.8 実機）:** ツール実行許可ダイアログは以下の形式。
> ```
> Requesting permission for: echo hello > out.txt
> Do you want to proceed?
> > 1. Yes
>   2. Yes, and always allow in this conversation for commands that start with 'echo'
>   3. Yes, and always allow for commands that start with 'echo' (Persist to settings.json)
>   4. No
> ```
> デフォルト選択は「1. Yes」(`>` がカーソル)。検出文字列は `Do you want to proceed?`、応答は Enter（autoYes 時の `TapEnter`）で承認できることを確認。

### 8c. `CheckAndHandleTrustPrompt()` 条件追加

**ファイル:** `session/instance.go`（`CheckAndHandleTrustPrompt()` 関数内、約339行目）

```go
// Before:
if !strings.HasSuffix(program, tmux.ProgramClaude) &&
    !strings.HasSuffix(program, tmux.ProgramAider) &&
    !strings.HasSuffix(program, tmux.ProgramGemini) {
    return false
}

// After:
if !strings.HasSuffix(program, tmux.ProgramClaude) &&
    !strings.HasSuffix(program, tmux.ProgramAider) &&
    !strings.HasSuffix(program, tmux.ProgramGemini) &&
    !strings.HasSuffix(program, tmux.ProgramAgy) {
    return false
}
```

### 8d. `tmux.go` の `CheckAndHandleTrustPrompt()` 内の応答処理

**ファイル:** `session/tmux/tmux.go`

agy のトラストプロンプトに対応するキー入力を追加。
現在 Gemini は `TapDAndEnter()`、Claude は `TapEnter()` を使っている。

> **調査結果（agy 1.0.8 実機）:** 初回起動時のフォルダ信頼プロンプトは以下の形式。
> ```
> Do you trust the contents of this project?
> Antigravity CLI requires permission to read, edit, and execute files here.
> > Yes, I trust this folder
>   No, exit
> ```
> デフォルト選択は「Yes, I trust this folder」(`>` がカーソル)。Claude と同じく **`TapEnter()`** で承認できる
> （Gemini の `TapDAndEnter()` ではない）。検出文字列は `Do you trust the contents of this project?`。
> `CheckAndHandleTrustPrompt()` に Claude ブランチと else(Gemini/Aider) の間へ agy 専用 `else if` を追加した。

### 8e. help.go の説明文更新（任意）

**ファイル:** `app/help.go`（約41行目）

```go
// Before:
"A terminal UI that manages multiple Claude Code (and other local agents) in separate workspaces.",

// After:
"A terminal UI that manages multiple Claude Code, agy (and other local agents) in separate workspaces.",
```

### 8f. main.go のプログラム例更新（任意）

**ファイル:** `main.go`（約150行目）

```go
// Before:
"Program to run in new instances (e.g. 'aider --model ollama_chat/gemma3:1b')"

// After:
"Program to run in new instances (e.g. 'claude', 'agy', 'aider --model ollama_chat/gemma3:1b')"
```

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

Step 8 (agy 対応)
    ├── 8a〜8c はプロンプト文字列の事前調査後に実施
    └── 8d はプログラム定数追加後に独立して実施可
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
8. `agy` を program に指定したインスタンスを作成 → 信頼プロンプトが自動処理される

---

## 既知リスクと対策

| リスク                                                   | 対策                                                                         |
| -------------------------------------------------------- | ---------------------------------------------------------------------------- |
| `has-session -t=name` が psmux で exact-match にならない | Step 7 で事前確認。問題時は `tmux ls` 出力をフィルタする方式に変更           |
| `capture-pane -e` の ANSI 出力フォーマット差異           | 表示上のずれは初期リリース後に対処（機能は損なわない）                       |
| ConPTY の二重ラップ（go-pty + psmux 内部）               | 問題が出た場合は Windows の `Restore()` のみ `exec.Cmd` 直接パイプに切り替え |
| `mouse on` が ConPTY 環境で誤動作                        | エラー時は警告ログのみ（既に `InfoLog` になっている）                        |