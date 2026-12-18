//go:build !windows

package subprocess

import (
	"context"
	"os/exec"
)

// CommandContext prepares the installer tools with standard Go semantics.
func CommandContext(ctx context.Context, name string, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, name, args...)
}
