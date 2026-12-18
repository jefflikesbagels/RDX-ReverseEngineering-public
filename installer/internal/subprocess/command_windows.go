//go:build windows

package subprocess

import (
	"context"
	"os/exec"
	"syscall"
)

// CREATE_NO_WINDOW prevents a new console from flashing whenever the desktop
// installer starts a command-line tool. Callers still control the I/O handles.
const createNoWindow = 0x08000000

func CommandContext(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	return cmd
}
