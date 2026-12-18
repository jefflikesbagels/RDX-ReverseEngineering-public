package subprocess

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
)

func TestCommandRetainsCallerControl(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := CommandContext(ctx, exe, "path with spaces", "a&b")
	if !slices.Equal(cmd.Args, []string{exe, "path with spaces", "a&b"}) {
		t.Fatalf("argument boundaries changed: %q", cmd.Args)
	}
	if cmd.Env != nil || cmd.Dir != "" || cmd.Stdin != nil || cmd.Stdout != nil || cmd.Stderr != nil {
		t.Fatal("the caller must configure the environment, directory and I/O")
	}
	cancel()
	if err := cmd.Run(); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected canceled command, got %v", err)
	}
}
