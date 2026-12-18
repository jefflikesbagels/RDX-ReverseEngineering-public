package subprocess

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Run this test executable as the child tool. A GUI may capture standard I/O
// even though no console should be attached to the process.
func TestToolDoesNotCreateConsole(t *testing.T) {
	const child = "HACKURA_TEST_CONSOLE_CHILD"
	if os.Getenv(child) == "yes" {
		getWindow := syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleWindow")
		if hwnd, _, _ := getWindow.Call(); hwnd != 0 {
			t.Fatal("child tool acquired a console window")
		}
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Printf("tool received %q\n", data)
		return
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := CommandContext(ctx, exe, "-test.run=^TestToolDoesNotCreateConsole$")
	if cmd.SysProcAttr == nil || cmd.SysProcAttr.CreationFlags&createNoWindow == 0 {
		t.Fatal("missing CREATE_NO_WINDOW")
	}
	cmd.Env = append(os.Environ(), child+"=yes")
	cmd.Stdin = strings.NewReader("hello")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), `tool received "hello"`) {
		t.Fatalf("child tool check: %v %s", err, out)
	}
}
