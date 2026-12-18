package toolchain

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

const (
	powerShellVersion = "7.7.1"
	powerShellDir     = "powershell-" + powerShellVersion
	powerShellURL     = "https://github.com/PowerShell/PowerShell/releases/download/v" + powerShellVersion + "/"
)

// The Linux URL and digest match the original T400 launcher. Both SHA-256
// values are from the official PowerShell release's x64 portable archives.
var powerShellPackages = map[string]download{
	"linux":   {powerShellURL + "powershell-" + powerShellVersion + "-linux-x64.tar.gz", "a65a8c81e51dbc4d4f492c737b0a0c635444107748bfb470b04819932dde79eb"},
	"windows": {powerShellURL + "PowerShell-" + powerShellVersion + "-win-x64.zip", "8f4c3878c8da9a5a599c23294fd585ab3c4269a4ec140cf18b7904cdca132a48"},
}

// A partially unpacked portable runtime is unusable even when pwsh exists.
// All files in a managed installation must be regular files, never links.
func portablePowerShell(dir string) string {
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() {
		return ""
	}
	host := "libhostfxr.so"
	if runtime.GOOS == "windows" {
		host = "hostfxr.dll"
	}
	exe := executable("pwsh")
	for _, name := range []string{exe, host, "pwsh.deps.json", "pwsh.runtimeconfig.json", "pwsh.dll", "System.Management.Automation.dll"} {
		st, err := os.Lstat(filepath.Join(dir, name))
		if err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
			return ""
		}
	}
	path := filepath.Join(dir, exe)
	if !available(path, true) {
		return ""
	}
	return path
}

// Discovery is passive. The bundled script checks the running major version.
// Nix supplies a wrapped pwsh on PATH and cannot run upstream Linux binaries.
func findPowerShell() string {
	if !onNix() {
		if cache, err := os.UserCacheDir(); err == nil && filepath.IsAbs(cache) {
			if path := portablePowerShell(filepath.Join(cache, "hackura", powerShellDir)); path != "" {
				return path
			}
		}
	}
	if runtime.GOOS == "windows" {
		if base := os.Getenv("ProgramFiles"); filepath.IsAbs(base) {
			path := filepath.Join(base, "PowerShell", "7", "pwsh.exe")
			if available(path, true) {
				return path
			}
		}
	}
	if path, err := exec.LookPath(executable("pwsh")); err == nil && filepath.IsAbs(path) && available(path, true) {
		return path
	}
	return ""
}

// SetupPowerShell installs Microsoft's portable x64 runtime after explicit
// consent. Never modify PATH, machine settings, a project or a tester kit.
func SetupPowerShell(ctx context.Context, log func(string)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if findPowerShell() != "" {
		return nil
	}
	if onNix() {
		return errors.New("PowerShell 7 is missing from the Nix environment. Use the Hackura Nix package or its development shell")
	}
	pkg, ok := powerShellPackages[runtime.GOOS]
	if !ok || runtime.GOARCH != "amd64" {
		return errors.New("automatic PowerShell setup supports Windows and Linux x86-64. Install PowerShell 7 and make pwsh available on PATH")
	}
	if log == nil {
		log = func(string) {}
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	if !filepath.IsAbs(cache) {
		return errors.New("an absolute user cache directory is required for PowerShell")
	}
	cache = filepath.Join(cache, "hackura")
	if err := os.MkdirAll(cache, 0700); err != nil {
		return err
	}
	dest := filepath.Join(cache, powerShellDir)
	if _, err := os.Lstat(dest); err == nil {
		return fmt.Errorf("PowerShell cache %s is incomplete. Move it aside and retry", dest)
	} else if !os.IsNotExist(err) {
		return err
	}
	stage, err := os.MkdirTemp(cache, "pwsh-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	log("Downloading portable PowerShell " + powerShellVersion + " and verifying SHA-256.")
	if err := pkg.installArchive(ctx, stage, flat, log); err != nil {
		return fmt.Errorf("PowerShell setup: %w", err)
	}
	if portablePowerShell(stage) == "" {
		return errors.New("incomplete portable PowerShell archive")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := publish(stage, dest); err != nil {
		return err
	}
	log("PowerShell 7 is ready.")
	return nil
}
