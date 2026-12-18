//go:build linux

package toolchain

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testStorePath = "/nix/store/0123456789abcdfghijklmnpqrsvwxyz-"

func TestNixSDKCacheRequiresPinnedRecipeAndStoreTarget(t *testing.T) {
	old := nixSDKExpression
	defer func() { nixSDKExpression = old }()
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("HACKURA_NIX_SDK", filepath.Join(cache, "sdk.nix"))
	t.Setenv("PATH", cache)
	stub(t, filepath.Join(cache, "nix-build"))
	for _, expr := range []string{"", "sdk.nix", filepath.Join(cache, "sdk.nix"), testStorePath + "tools/sdk.nix", testStorePath + "hackura-nix-tools/../sdk.nix"} {
		nixSDKExpression = expr
		if NixSDKAvailable() || nixSDKRoot() != "" {
			t.Fatalf("accepted untrusted recipe %q", expr)
		}
	}
	nixSDKExpression = testStorePath + "hackura-nix-tools/sdk.nix"
	if root := nixSDKRoot(); root == "" || filepath.Dir(root) != filepath.Join(cache, "hackura") {
		t.Fatalf("unexpected per-user root %q", root)
	}
	target := testStorePath + "androidsdk"
	for _, dest := range []string{target, target + "/../other", cache, "relative", testStorePath + "other", "/nix/store/short-androidsdk"} {
		link := filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(dest, link); err != nil {
			t.Fatal(err)
		}
		got := cachedNixSDK(link)
		if (dest == target && got != target+"/libexec/android-sdk") || (dest != target && got != "") {
			t.Fatalf("SDK from %q = %q", dest, got)
		}
	}
	for _, path := range []string{testStorePath + "nix-2.28.5/bin/nix", testStorePath + "lix-2.94/bin/nix-build"} {
		if !nixPath.MatchString(path) {
			t.Fatalf("rejected %s", path)
		}
	}
	if nixPath.MatchString(filepath.Join(cache, "nix-build")) {
		t.Error("accepted PATH override")
	}
}

func TestNixSDKSubprocess(t *testing.T) {
	dir := t.TempDir()
	builder, root := filepath.Join(dir, "nix-build"), filepath.Join(dir, "out link")
	t.Setenv("HACKURA_SIGNING_PASSWORD", "sensitive")
	t.Setenv("RDX_DIAGNOSTIC_SIGNING_PASSWORD", "sensitive")
	t.Setenv("NIX_CONFIG", "sensitive")
	// Deliberately return success without a complete SDK.
	script := `#!/bin/sh
set -eu
test "$#" -eq 3
test "$1" = "pinned recipe"
test "$2" = "--out-link"
test "$3" = "$PWD/out link"
test -z "${HACKURA_SIGNING_PASSWORD-}${RDX_DIAGNOSTIC_SIGNING_PASSWORD-}${NIX_CONFIG-}"
test "$PATH" = /run/current-system/sw/bin
echo sensitive >&2
echo ran > "$3"
`
	if err := os.WriteFile(builder, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	var logs []string
	call := func(ctx context.Context) error {
		return setupNixSDK(ctx, builder, "pinned recipe", root, func(s string) { logs = append(logs, s) })
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := call(ctx); !errors.Is(err, context.Canceled) || len(logs) != 0 {
		t.Fatalf("cancel: %v", err)
	}
	err := call(context.Background())
	if err == nil || !strings.Contains(err.Error(), "did not provide") || strings.Contains(strings.Join(logs, " ")+err.Error(), "sensitive") {
		t.Fatalf("unverified build or unexpected output: %v %v", err, logs)
	}
	if data, err := os.ReadFile(root); err != nil || string(data) != "ran\n" {
		t.Fatalf("fixture did not run: %q %v", data, err)
	}
	if err := call(context.Background()); err == nil || !strings.Contains(err.Error(), "unexpected Nix SDK cache entry") || len(logs) != 1 {
		t.Fatalf("would replace existing path: %v", err)
	}
}
