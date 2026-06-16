package tmux

import (
	"os/exec"

	gopty "github.com/aymanbagabas/go-pty"
)

// PtyFactory creates and starts PTY-backed processes. The returned gopty.Pty
// is an io.ReadWriteCloser that can also be resized, abstracting over creack/pty
// on Unix and ConPTY on Windows.
type PtyFactory interface {
	Start(cmd *exec.Cmd) (gopty.Pty, error)
	Close()
}

// Pty starts a "real" pseudo-terminal using the cross-platform go-pty package.
// On Unix it is backed by creack/pty; on Windows by ConPTY.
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
