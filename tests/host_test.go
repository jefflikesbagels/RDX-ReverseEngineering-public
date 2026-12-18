// These host tests deliberately compile only the receiver's plain Java classes.
package host_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

func jdkTool(t *testing.T, name string) string {
	t.Helper()
	path := name
	if home := os.Getenv("JAVA_HOME"); home != "" {
		if runtime.GOOS == "windows" {
			path += ".exe"
		}
		path = filepath.Join(home, "bin", path)
	}
	exe, err := exec.LookPath(path)
	if err != nil {
		t.Fatalf("%s missing. Set JAVA_HOME to a JDK 17 directory or put the JDK on PATH: %v", name, err)
	}
	version := run(t, exe, "--version")
	if !regexp.MustCompile(`(?m)^(javac|java|openjdk) 17([. +\r\n-]|$)`).MatchString(version) {
		t.Fatalf("JDK 17 required, %s reported %s", exe, version)
	}
	return exe
}

func run(t *testing.T, exe string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	output, err := exec.CommandContext(ctx, exe, args...).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("%s timed out: %s", exe, output)
	}
	if err != nil {
		t.Fatalf("%s: %v\n%s", exe, err, output)
	}
	return strings.TrimSpace(string(output))
}

func TestJavaHost(t *testing.T) {
	javac, java := jdkTool(t, "javac"), jdkTool(t, "java")
	classes := t.TempDir()
	helper := filepath.FromSlash("../receiver/usb-helper/source/com/rdx/fullscreen/usbhelper")
	protocol := filepath.FromSlash("../receiver/src/com/google/android/projection/protocol")
	args := []string{
		"-encoding", "UTF-8", "-source", "7", "-target", "7", "-Xlint:-options", "-proc:none",
		"-classpath", classes, "-d", classes,
		filepath.Join(helper, "InputEvents.java"),
		filepath.Join(helper, "VideoGeometry.java"),
		filepath.Join(helper, "FocusCaptureBudget.java"),
		filepath.Join(helper, "HondaPhonePolicy.java"),
		filepath.Join(protocol, "PcmFrames.java"),
		filepath.Join(protocol, "AudioFocusPolicy.java"),
	}
	tests := []string{"InputPcmTest", "VideoGeometryTest", "HondaPhonePolicyTest", "FocusCaptureBudgetTest", "HoverContactReplayTest"}
	for _, name := range tests {
		args = append(args, name+".java")
	}
	run(t, javac, args...)

	for _, name := range tests {
		t.Run(name, func(t *testing.T) {
			args := []string{"-cp", classes, name}
			if name == "HoverContactReplayTest" {
				// Two synthetic contacts. Ignore the other process and suppress one duplicate DOWN.
				capture := filepath.Join(t.TempDir(), "synthetic.txt")
				data := `test 42 RDX.AAOVERLAY: TOUCH #1 DOWN raw=0
test 42 RDX.AAOVERLAY: TOUCH #2 DOWN raw=0
test 42 RDX.AAOVERLAY: TOUCH #3 MOVE raw=1
test 51 RDX.AAOVERLAY: TOUCH #1 DOWN raw=0
test 42 RDX.AAOVERLAY: TOUCH #4 UP raw=1
test 42 RDX.AAOVERLAY: TOUCH #5 DOWN raw=2
test 42 RDX.AAOVERLAY: TOUCH #6 UP raw=2
`
				if err := os.WriteFile(capture, []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
				args = append(args, capture, "42", "1", "6")
			}
			output := run(t, java, args...)
			if !strings.Contains(output, "PASS: ") {
				t.Fatalf("missing Java success message: %s", output)
			}
			t.Log(output)
		})
	}
}
