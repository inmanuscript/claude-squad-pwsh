package tmux

import (
	cmd2 "claude-squad/cmd"
	"context"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"claude-squad/cmd/cmd_test"

	gopty "github.com/aymanbagabas/go-pty"
	"github.com/stretchr/testify/require"
)

// mockPty wraps an *os.File to satisfy the gopty.Pty interface in tests.
// Command/CommandContext are unused because the mock factory returns the Pty directly.
type mockPty struct{ *os.File }

func (m *mockPty) Command(name string, args ...string) *gopty.Cmd { return nil }
func (m *mockPty) CommandContext(ctx context.Context, name string, args ...string) *gopty.Cmd {
	return nil
}
func (m *mockPty) Resize(width int, height int) error { return nil }

type MockPtyFactory struct {
	t *testing.T

	// dir is a mock-owned temp directory, kept separate from t.TempDir() so
	// that file handles can be closed before the directory is removed. On
	// Windows, open files cannot be deleted, which would otherwise break the
	// test's TempDir cleanup.
	dir string

	// Array of commands and the corresponding file handles representing PTYs.
	cmds  []*exec.Cmd
	files []*os.File
}

func (pt *MockPtyFactory) Start(cmd *exec.Cmd) (gopty.Pty, error) {
	filePath := filepath.Join(pt.dir, fmt.Sprintf("pty-%d", rand.Int63()))
	f, err := os.OpenFile(filePath, os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return nil, err
	}
	pt.cmds = append(pt.cmds, cmd)
	pt.files = append(pt.files, f)
	return &mockPty{File: f}, nil
}

func (pt *MockPtyFactory) Close() {}

func NewMockPtyFactory(t *testing.T) *MockPtyFactory {
	dir, err := os.MkdirTemp("", "mockpty-*")
	require.NoError(t, err)
	pt := &MockPtyFactory{t: t, dir: dir}
	t.Cleanup(func() {
		for _, f := range pt.files {
			_ = f.Close()
		}
		_ = os.RemoveAll(pt.dir)
	})
	return pt
}

func TestSanitizeName(t *testing.T) {
	session := NewTmuxSession("asdf", "program")
	require.Equal(t, TmuxPrefix+"asdf", session.sanitizedName)

	session = NewTmuxSession("a sd f . . asdf", "program")
	require.Equal(t, TmuxPrefix+"asdf__asdf", session.sanitizedName)
}

// startTestSession starts a session whose capture-pane output is controlled by
// captureContent, and returns the session plus the attached PTY file so the test
// can inspect bytes written by TapEnter/TapDAndEnter.
func startTestSession(t *testing.T, program string, captureContent *string) (*TmuxSession, *os.File) {
	ptyFactory := NewMockPtyFactory(t)
	created := false
	cmdExec := cmd_test.MockCmdExec{
		RunFunc: func(cmd *exec.Cmd) error {
			if strings.Contains(cmd.String(), "has-session") && !created {
				created = true
				return fmt.Errorf("session already exists")
			}
			return nil
		},
		OutputFunc: func(cmd *exec.Cmd) ([]byte, error) {
			return []byte(*captureContent), nil
		},
	}
	session := newTmuxSession("test-session", program, ptyFactory, cmdExec)
	require.NoError(t, session.Start(t.TempDir()))
	// files[1] is the attach-session PTY that ptmx writes to.
	return session, ptyFactory.files[1]
}

func TestCheckAndHandleTrustPromptAgy(t *testing.T) {
	content := "Do you trust the contents of this project?\n> Yes, I trust this folder\n  No, exit"
	session, ptmxFile := startTestSession(t, ProgramAgy, &content)

	require.True(t, session.CheckAndHandleTrustPrompt())

	// TapEnter should have written a carriage return (0x0D) to the PTY.
	_, err := ptmxFile.Seek(0, 0)
	require.NoError(t, err)
	written, err := os.ReadFile(ptmxFile.Name())
	require.NoError(t, err)
	require.Equal(t, []byte{0x0D}, written)

	// Without the trust prompt, nothing is handled.
	content = "just some regular output"
	require.False(t, session.CheckAndHandleTrustPrompt())
}

func TestHasUpdatedAgyPrompt(t *testing.T) {
	content := "Requesting permission for: echo hello\nDo you want to proceed?\n> 1. Yes\n  4. No"
	session, _ := startTestSession(t, ProgramAgy, &content)

	_, hasPrompt := session.HasUpdated()
	require.True(t, hasPrompt)

	content = "no pending prompt here"
	_, hasPrompt = session.HasUpdated()
	require.False(t, hasPrompt)
}

func TestStartTmuxSession(t *testing.T) {
	ptyFactory := NewMockPtyFactory(t)

	created := false
	cmdExec := cmd_test.MockCmdExec{
		RunFunc: func(cmd *exec.Cmd) error {
			if strings.Contains(cmd.String(), "has-session") && !created {
				created = true
				return fmt.Errorf("session already exists")
			}
			return nil
		},
		OutputFunc: func(cmd *exec.Cmd) ([]byte, error) {
			return []byte("output"), nil
		},
	}

	workdir := t.TempDir()
	session := newTmuxSession("test-session", "claude", ptyFactory, cmdExec)

	err := session.Start(workdir)
	require.NoError(t, err)
	require.Equal(t, 2, len(ptyFactory.cmds))
	require.Equal(t, fmt.Sprintf("%s new-session -d -s claudesquad_test-session -c %s claude", muxCommand(), workdir),
		cmd2.ToString(ptyFactory.cmds[0]))
	require.Equal(t, fmt.Sprintf("%s attach-session -t claudesquad_test-session", muxCommand()),
		cmd2.ToString(ptyFactory.cmds[1]))

	require.Equal(t, 2, len(ptyFactory.files))

	// File should be closed.
	_, err = ptyFactory.files[0].Stat()
	require.Error(t, err)
	// File should be open
	_, err = ptyFactory.files[1].Stat()
	require.NoError(t, err)
}
