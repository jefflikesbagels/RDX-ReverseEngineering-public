package toolchain

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"time"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/subprocess"
)

// Set only by the Nix packages at link time. Never load a project-local or
// environment-supplied Nix expression, even when running inside a nix-shell.
var nixSDKExpression string

const storePrefix = "^/nix/store/[0-9abcdfghijklmnpqrsvwxyz]{32}-"

var (
	recipePath = regexp.MustCompile(storePrefix + "hackura-nix-tools/sdk[.]nix$")
	sdkPath    = regexp.MustCompile(storePrefix + "androidsdk$")
	nixPath    = regexp.MustCompile(storePrefix + "(nix|lix)-[a-zA-Z0-9._+-]+/bin/(nix|nix-build)$")
)

// Only the system Nix command can provision the SDK. In particular, do not
// honor a nix-build shadowing it via a writable directory on PATH.
func nixBuilder() string {
	if runtime.GOOS != "linux" || !recipePath.MatchString(nixSDKExpression) {
		return ""
	}
	if p, err := filepath.EvalSymlinks(nixSDKExpression); err != nil || p != nixSDKExpression || !available(p, false) {
		return ""
	}
	p, err := filepath.EvalSymlinks("/run/current-system/sw/bin/nix-build")
	if err != nil || !nixPath.MatchString(p) || !available(p, true) {
		return ""
	}
	return p
}

// NixSDKAvailable performs a passive preflight for the optional, licensed SDK.
func NixSDKAvailable() bool {
	return nixBuilder() != "" && nixSDKRoot() != ""
}

// One garbage-collection root per pinned recipe. Windows and ordinary Linux
// distributions never install or consume this link.
func nixSDKRoot() string {
	cache, err := os.UserCacheDir()
	if err != nil || !filepath.IsAbs(cache) || !recipePath.MatchString(nixSDKExpression) {
		return ""
	}
	return filepath.Join(cache, "hackura", filepath.Base(filepath.Dir(nixSDKExpression))+"-sdk")
}

func cachedNixSDK(root string) string {
	target, err := os.Readlink(root)
	if err != nil || !sdkPath.MatchString(target) {
		return ""
	}
	// Keep the immutable store path, not the user-writable cache symlink.
	return filepath.Join(target, "libexec", "android-sdk")
}

// setupNixSDK is reachable only after approval of the full SDK setup. No
// Android license acceptance or SDK evaluation occurs in the USB-only flow.
func setupNixSDK(ctx context.Context, builder, recipe, root string, log func(string)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir := filepath.Dir(root)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if _, err := os.Lstat(root); err == nil {
		return fmt.Errorf("unexpected Nix SDK cache entry %s. Move it aside and retry", root)
	} else if !os.IsNotExist(err) {
		return err
	}
	log("Preparing Android SDK 33 and Build-Tools 32.0.0 with Nix. The first build may take several minutes.")
	ctx, cancel := context.WithTimeout(ctx, 25*time.Minute)
	defer cancel()
	// nix-build is normally a symlink to the multi-call nix executable.
	cmd := subprocess.CommandContext(ctx, builder, recipe, "--out-link", root)
	cmd.Args[0] = "nix-build"
	cmd.Dir = dir
	cmd.Env = []string{"PATH=/run/current-system/sw/bin"}
	for _, key := range []string{"HOME", "USER", "LOGNAME", "XDG_CACHE_HOME", "SSL_CERT_FILE", "NIX_SSL_CERT_FILE"} {
		if v, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+v)
		}
	}
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("Nix SDK setup failed (%w). Check internet access, free space and the Nix daemon, then retry", err)
	}
	if sdk := cachedNixSDK(root); sdk == "" || !sdkReady(sdk) {
		return errors.New("Nix did not provide the required Android SDK 33 and Build-Tools 32.0.0")
	}
	return nil
}
