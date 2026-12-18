package toolchain

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// Fetch the exact components the Java build uses. No SDK manager,
// forwarding scripts or additional downloads are required. Google lists
// the archive names in https://dl.google.com/android/repository/repository2-1.xml.
type download struct{ url, digest string }
type bundles struct{ jdk, buildTools, adb download }

const (
	temurin              = "https://github.com/adoptium/temurin17-binaries/releases/download/jdk-17.0.21.1%2B2/OpenJDK17U-jdk_x64_"
	android              = "https://dl.google.com/android/repository/"
	platformToolsVersion = "37.0.3"
	platformToolsDir     = "platform-tools-" + platformToolsVersion
	platformToolsURL     = android + "platform-tools_r" + platformToolsVersion
)

var android33 = download{android + "platform-33-ext3_r03.zip", "b32b10f787867987f03ae8e101d217e053a9065b7136379fb353b388379aed1d"}

var packages = map[string]bundles{
	"linux": {
		download{temurin + "linux_hotspot_17.0.21.1_2.tar.gz", "0b0ac5eab6db6abaec68c9913bcddb31321e5da411c45073d520d9c125e6f7b4"},
		download{android + "build-tools_r32-linux.zip", "71dc74fc7645b36cc45669a0f0e73f822d79ee8a58a6a00a6a9335b83d38fc07"},
		download{platformToolsURL + "-linux.zip", "214548146cadb2ca3508143d8a1d4be4c59de5bb837253e3ede89ed74cf450d1"},
	},
	"windows": {
		download{temurin + "windows_hotspot_17.0.21.1_2.zip", "eafba0944f777abdc74d5aad16049c9b5a1275b6ce99e2939ba9f7f3e6f08c87"},
		download{android + "210b77e4bc623bd4cdda4dae790048f227972bd2.build-tools_r32-windows.zip", "98637c8a50ef4fb17eb9408235a610c734e9047dbd5c2cfc2f45131bc837fbb0"},
		download{platformToolsURL + "-win.zip", "89d108360a3bf2924d3bea837239edaccc22fd6ff5befd3787c4348a9fe4f09d"},
	},
}

// Setup requires explicit user acceptance of the Android SDK terms before
// calling. It does not modify the system JDK, SDK or an existing tester kit.
func Setup(ctx context.Context, root string, log func(string)) error {
	return setup(ctx, root, log, false)
}

// SetupADB requires the same SDK license acceptance as Setup. It fetches
// only Platform-Tools, enough to connect and install bundled Diagnostics.
func SetupADB(ctx context.Context, root string, log func(string)) error {
	return setup(ctx, root, log, true)
}

func setup(ctx context.Context, root string, log func(string), adbOnly bool) error {
	if log == nil {
		log = func(string) {}
	}
	tools := Discover(root)
	ready := "JDK 17, Android SDK and ADB are ready."
	if adbOnly {
		ready = "Android Debug Bridge is ready."
	}
	if tools.ADB != "" && (adbOnly || (tools.JavaHome != "" && tools.SDK != "")) {
		log(ready)
		return nil
	}
	if onNix() {
		if !adbOnly && tools.SDK == "" && tools.JavaHome != "" && tools.ADB != "" {
			builder, root := nixBuilder(), nixSDKRoot()
			if builder != "" && root != "" {
				if err := setupNixSDK(ctx, builder, nixSDKExpression, root, log); err != nil {
					return err
				}
				log(ready)
				return nil
			}
		}
		return errors.New("missing Nix tools. Use the Hackura Nix package or start Hackura inside its development shell")
	}
	pkg, ok := packages[runtime.GOOS]
	if !ok || runtime.GOARCH != "amd64" {
		return errors.New("automatic setup supports Windows and Linux x86-64. Set JAVA_HOME and ANDROID_HOME manually on this system")
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	cache = filepath.Join(cache, "hackura")
	if err = os.MkdirAll(cache, 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(cache, "setup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if tools.ADB == "" {
		log("Downloading Android Platform-Tools " + platformToolsVersion + " for ADB and verifying SHA-256.")
		dest := filepath.Join(stage, platformToolsDir)
		if err := pkg.adb.install(ctx, dest, log); err != nil {
			return fmt.Errorf("ADB setup: %w", err)
		}
		if standaloneADB(dest) == "" {
			return errors.New("incomplete Android Platform-Tools archive")
		}
		if err := publish(dest, filepath.Join(cache, platformToolsDir)); err != nil {
			return err
		}
	}
	if !adbOnly && tools.JavaHome == "" {
		log("Downloading Temurin JDK 17 and verifying SHA-256.")
		dest := filepath.Join(stage, "jdk17")
		if err := pkg.jdk.install(ctx, dest, log); err != nil {
			return fmt.Errorf("JDK setup: %w", err)
		}
		if !jdk17(dest) {
			return errors.New("JDK archive missing tools, set JAVA_HOME to JDK 17")
		}
		if err := publish(dest, filepath.Join(cache, "jdk17")); err != nil {
			return err
		}
	}
	if !adbOnly && tools.SDK == "" {
		sdk := filepath.Join(stage, "sdk")
		log("Downloading Android Platform 33 and verifying SHA-256.")
		if err := android33.install(ctx, filepath.Join(sdk, "platforms", "android-33"), log); err != nil {
			return fmt.Errorf("Android Platform setup: %w", err)
		}
		log("Downloading Android Build-Tools 32.0.0 and verifying SHA-256.")
		if err := pkg.buildTools.install(ctx, filepath.Join(sdk, "build-tools", "32.0.0"), log); err != nil {
			return fmt.Errorf("Android Build-Tools setup: %w", err)
		}
		if !sdkReady(sdk) {
			return errors.New("incomplete Android SDK archives. Set ANDROID_HOME to a complete Android SDK")
		}
		if err := publish(sdk, filepath.Join(cache, "sdk")); err != nil {
			return err
		}
	}
	log(ready)
	return nil
}

func publish(from, to string) error {
	if _, err := os.Lstat(to); err == nil {
		return fmt.Errorf("cache folder %s already exists but is incomplete. Move it aside and retry", to)
	} else if !os.IsNotExist(err) {
		return err
	}
	return os.Rename(from, to)
}

// PublicEnv removes signing passwords from the environment passed to tools
// that do not sign artifacts, including runtime and browser launchers.
func PublicEnv() []string {
	return slices.DeleteFunc(os.Environ(), func(pair string) bool {
		name, _, _ := strings.Cut(pair, "=")
		return strings.EqualFold(name, "HACKURA_SIGNING_PASSWORD") || strings.EqualFold(name, "RDX_DIAGNOSTIC_SIGNING_PASSWORD")
	})
}
