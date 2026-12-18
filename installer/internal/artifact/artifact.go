// Package artifact checks an APK before it can be passed to Android.
package artifact

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/device"
	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/subprocess"
	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/toolchain"
)

// This exact diagnostic is already signed and audited in downloads/. No SDK
// installation is necessary to use it on a computer with platform-tools.
const DiagnosticHash = "6727ea2dbbd93f19e477dc9467573adfce50a9081c1b889be771c31e03718473"

type APK struct {
	Path    string `json:"path"`
	Package string `json:"package"`
	SHA256  string `json:"sha256"`
	Label   string `json:"label"`
}

func DefaultPath(root string, diagnostic bool) string {
	if diagnostic {
		return filepath.Join(root, "downloads", "headunit-diagnostics-0.1.0.apk")
	}
	return filepath.Join(root, "installer", "app", "hackura.apk")
}

// Snapshot isolates the bytes passed to Android from subsequent changes to
// the selected file. The caller must discard the copy after the operation.
func (a APK) Snapshot() (string, func(), error) {
	dir, err := os.MkdirTemp("", "hackura-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	name := filepath.Join(dir, "signed.apk")
	out, err := os.OpenFile(name, os.O_EXCL|os.O_WRONLY|os.O_CREATE, 0600)
	if err != nil {
		cleanup()
		return "", nil, err
	}
	hash, err := copyHash(a.Path, out)
	closeErr := out.Close()
	if err != nil || closeErr != nil || hash != a.SHA256 {
		cleanup()
		return "", nil, errors.New("APK unavailable or changed after verification. Select the correct file and retry")
	}
	return name, cleanup, nil
}

func copyHash(name string, w io.Writer) (string, error) {
	f, err := os.Open(name)
	if err != nil {
		return "", fmt.Errorf("cannot open APK %q. Choose a signed APK or build one first", name)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > 512<<20 {
		return "", errors.New("expected a nonempty APK up to 512 MiB")
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(h, w), io.LimitReader(f, st.Size()+1))
	if err != nil || n != st.Size() {
		return "", errors.New("cannot read the complete APK")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func Verify(ctx context.Context, tools toolchain.Tools, path, pkg string) (APK, error) {
	var a APK
	path, err := filepath.Abs(path)
	if err != nil || !strings.EqualFold(filepath.Ext(path), ".apk") {
		return a, errors.New("select an APK file")
	}
	hash, err := copyHash(path, io.Discard)
	if err != nil {
		return a, err
	}
	if hash == DiagnosticHash {
		if pkg != device.DiagnosticPackage {
			return a, errors.New("this is Head Unit Diagnostics. Select the Diagnostics target")
		}
		return APK{path, pkg, hash, "0.1.0"}, nil
	}
	if pkg != device.HackuraPackage && pkg != device.DiagnosticPackage {
		return a, errors.New("unknown package")
	}
	if tools.JavaHome == "" || tools.SDK == "" {
		return a, errors.New("local APK verification needs JDK 17 and Android Build-Tools 32.0.0. Run setup")
	}
	// Both the T400b and Go builders stage a hash alongside their output.
	var report struct{ SHA256, Package, Label string }
	meta, err := os.ReadFile(filepath.Join(filepath.Dir(path), "build.json"))
	if err == nil {
		if json.Unmarshal(bytes.TrimPrefix(meta, []byte("\ufeff")), &report) != nil || !strings.EqualFold(hash, report.SHA256) ||
			(report.Package != "" && report.Package != pkg) {
			return a, errors.New("build.json does not match the selected APK or target. Rebuild before installing")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return a, fmt.Errorf("cannot read build.json: %w", err)
	}
	item := APK{path, pkg, hash, "local"}
	// Validate a private snapshot, not a path that could change between checks.
	tmp, cleanup, err := item.Snapshot()
	if err != nil {
		return a, err
	}
	defer cleanup()
	bt := filepath.Join(tools.SDK, "build-tools", "32.0.0")
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	java := filepath.Join(tools.JavaHome, "bin", "java"+suffix)
	if err = publicCommand(ctx, java, "-jar", filepath.Join(bt, "lib", "apksigner.jar"), "verify", "--min-sdk-version", "21", tmp).Run(); err != nil {
		return a, errors.New("Android signature verification failed. Check the signed build and SDK")
	}
	aapt := filepath.Join(bt, "aapt"+suffix)
	data, err := publicCommand(ctx, aapt, "dump", "badging", tmp).Output()
	if err != nil || !strings.HasPrefix(string(data), "package: name='"+pkg+"'") {
		return a, fmt.Errorf("APK does not identify as %s", pkg)
	}
	if pkg == device.DiagnosticPackage {
		perms, err := publicCommand(ctx, aapt, "dump", "permissions", tmp).Output()
		if err != nil || strings.Contains(string(perms), "uses-permission") {
			return a, errors.New("diagnostic must request no permissions")
		}
	}
	if len(report.Label) < 64 && report.Label != "" && !strings.ContainsAny(report.Label, "\n\r\x1b") {
		item.Label = report.Label
	}
	return item, nil
}

func publicCommand(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := subprocess.CommandContext(ctx, name, args...)
	cmd.Env = toolchain.PublicEnv()
	return cmd
}
