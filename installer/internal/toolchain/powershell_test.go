package toolchain

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPowerShellReleasePins(t *testing.T) {
	for platform, asset := range map[string]string{
		"windows": "PowerShell-" + powerShellVersion + "-win-x64.zip",
		"linux":   "powershell-" + powerShellVersion + "-linux-x64.tar.gz",
	} {
		pin := powerShellPackages[platform]
		if pin.url != "https://github.com/PowerShell/PowerShell/releases/download/v"+powerShellVersion+"/"+asset || len(pin.digest) != 64 {
			t.Errorf("missing PowerShell pin for %s", platform)
		}
	}
}

func isolatePowerShell(t *testing.T) string {
	t.Helper()
	cache := t.TempDir()
	t.Setenv("PATH", t.TempDir())
	t.Setenv("ProgramFiles", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("LOCALAPPDATA", cache)
	for _, name := range []string{"JAVA_HOME", "ANDROID_HOME", "ANDROID_SDK_ROOT"} {
		t.Setenv(name, "")
	}
	return filepath.Join(cache, "hackura", powerShellDir)
}

func TestPowerShellDiscovery(t *testing.T) {
	isolatePowerShell(t)
	intercept(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("discovery or reuse made an unexpected request")
		return nil, nil
	})
	// Never select Windows PowerShell 5.1 or a relative pwsh executable.
	stub(t, filepath.Join(os.Getenv("PATH"), executable("powershell")))
	if got := Discover("").PowerShell; got != "" {
		t.Fatalf("legacy PowerShell accepted: %q", got)
	}
	path := filepath.Join(os.Getenv("PATH"), executable("pwsh"))
	stub(t, path)
	if runtime.GOOS == "linux" {
		t.Setenv("JAVA_HOME", "/nix/store/temurin")
	}
	if err := SetupPowerShell(context.Background(), nil); err != nil || Discover("").PowerShell != path {
		t.Fatalf("did not reuse pwsh wrapper: %v", err)
	}
	if onNix() {
		t.Setenv("PATH", "")
		if err := SetupPowerShell(context.Background(), nil); err == nil || !strings.Contains(err.Error(), "Nix") {
			t.Fatalf("missing Nix guidance: %v", err)
		}
	}
}

func TestSetupPortablePowerShell(t *testing.T) {
	dest := isolatePowerShell(t)
	old, ok := powerShellPackages[runtime.GOOS]
	if !ok || runtime.GOARCH != "amd64" || onNix() {
		t.Skip("requires a platform supporting portable downloads")
	}
	t.Cleanup(func() { powerShellPackages[runtime.GOOS] = old })
	// Both official archives have files directly at their root.
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, name := range []string{executable("pwsh"), "hostfxr.dll", "libhostfxr.so", "pwsh.deps.json", "pwsh.runtimeconfig.json", "pwsh.dll", "System.Management.Automation.dll", "Modules/Test/test.psd1"} {
		h := &zip.FileHeader{Name: name}
		h.SetMode(0755)
		entry, err := z.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(entry, "fixture"); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	pin := download{"https://example.invalid/portable.zip", fmt.Sprintf("%x", sha256.Sum256(b.Bytes()))}
	powerShellPackages[runtime.GOOS] = pin
	calls := 0
	intercept(t, func(r *http.Request) (*http.Response, error) {
		calls++
		if calls > 2 || r.URL.String() != pin.url {
			t.Fatalf("unexpected download: %s", r.URL)
		}
		data := b.Bytes()
		if calls == 1 {
			data = []byte("corrupt")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data)), ContentLength: int64(len(data))}, nil
	})
	if err := SetupPowerShell(context.Background(), nil); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("expected checksum failure: %v", err)
	}
	if files, err := os.ReadDir(filepath.Dir(dest)); err != nil || len(files) != 0 {
		t.Fatalf("failed setup left cache entries: %v, %v", files, err)
	}
	if err := SetupPowerShell(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if !available(filepath.Join(dest, "Modules", "Test", "test.psd1"), false) {
		t.Fatal("module directory structure lost")
	}
	want := filepath.Join(dest, executable("pwsh"))
	stub(t, filepath.Join(os.Getenv("PATH"), executable("pwsh")))
	if got := Discover("").PowerShell; got != want {
		t.Fatalf("expected cached pwsh, got %q", got)
	}
	t.Setenv("PATH", "")
	if err := SetupPowerShell(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dest, "pwsh.dll")
	if err := os.Remove(missing); err != nil {
		t.Fatal(err)
	}
	if Discover("").PowerShell != "" || SetupPowerShell(context.Background(), nil) == nil {
		t.Fatal("partial installation accepted or overwritten")
	}
	if runtime.GOOS == "linux" {
		if err := os.Symlink(want, missing); err != nil {
			t.Fatal(err)
		}
		if Discover("").PowerShell != "" {
			t.Fatal("linked DLL accepted in managed cache")
		}
	}
}
