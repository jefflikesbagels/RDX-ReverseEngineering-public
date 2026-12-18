package toolchain

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/subprocess"
)

// These archives and vendor hashes match the T400b tester kit. The Windows
// CLI stays pinned to 12.0 to avoid a broken sdkmanager.bat forwarding shim.
type download struct{ url, digest string }
type bundles struct{ jdk, cli download }

const (
	temurin = "https://github.com/adoptium/temurin17-binaries/releases/download/jdk-17.0.21.1%2B2/OpenJDK17U-jdk_x64_"
	android = "https://dl.google.com/android/repository/commandlinetools-"
)

var packages = map[string]bundles{
	"linux": {
		download{temurin + "linux_hotspot_17.0.21.1_2.tar.gz", "0b0ac5eab6db6abaec68c9913bcddb31321e5da411c45073d520d9c125e6f7b4"},
		download{android + "linux-17093898_latest.zip", "004febf4fc1c08a429c3a8bb9811ce5b48c69652"},
	},
	"windows": {
		download{temurin + "windows_hotspot_17.0.21.1_2.zip", "eafba0944f777abdc74d5aad16049c9b5a1275b6ce99e2939ba9f7f3e6f08c87"},
		download{android + "win-11076708_latest.zip", "3d2917302740f476999a091bc5558837c7a863c5"},
	},
}

// Setup requires explicit user acceptance of the Android SDK terms before
// calling. It does not modify the system JDK, SDK or an existing tester kit.
func Setup(ctx context.Context, root string, log func(string)) error {
	if log == nil {
		log = func(string) {}
	}
	tools := Discover(root)
	if tools.JavaHome != "" && tools.SDK != "" && tools.ADB != "" {
		log("JDK 17, Android SDK and ADB are ready.")
		return nil
	}
	if onNix() {
		return errors.New("missing Nix tools. Run nix-shell from the installer directory, then start the installer inside the shell")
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
	if tools.JavaHome == "" {
		log("Downloading Temurin JDK 17 and verifying SHA-256.")
		dest := filepath.Join(stage, "jdk17")
		if err := pkg.jdk.install(ctx, dest); err != nil {
			return fmt.Errorf("JDK setup: %w", err)
		}
		if !jdk17(dest) {
			return errors.New("JDK archive missing tools, set JAVA_HOME to JDK 17")
		}
		tools.JavaHome = filepath.Join(cache, "jdk17")
		if err := publish(dest, tools.JavaHome); err != nil {
			return err
		}
	}
	if tools.SDK == "" || tools.ADB == "" {
		log("Downloading Android command-line tools and verifying the Google checksum.")
		sdk := filepath.Join(stage, "sdk")
		if err := pkg.cli.install(ctx, filepath.Join(sdk, "cmdline-tools", "latest")); err != nil {
			return fmt.Errorf("Android tools setup: %w", err)
		}
		log("Installing Android Platform 33, Build-Tools 32.0.0 and platform-tools.")
		if err := installSDK(ctx, tools.JavaHome, sdk); err != nil {
			return err
		}
		if !sdkReady(sdk) || !available(sdkADB(sdk), true) {
			return errors.New("SDK Manager left missing tools. Set ANDROID_HOME to a complete Android SDK")
		}
		if err := publish(sdk, filepath.Join(cache, "sdk")); err != nil {
			return err
		}
	}
	log("JDK 17, Android SDK and ADB are ready.")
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

func (d download) install(ctx context.Context, dest string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.url, nil)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 15 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || len(via) > 8 {
			return errors.New("invalid download redirect")
		}
		return nil
	}}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("cannot download %s, check network access", d.url)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s returned HTTP %d", d.url, res.StatusCode)
	}
	if err := os.MkdirAll(dest, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(dest), "download-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err := d.verify(f, res.Body); err != nil {
		return err
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return extract(ctx, f, dest, strings.HasSuffix(d.url, ".tar.gz"))
}

func (d download) verify(dst io.Writer, src io.Reader) error {
	hash := sha256.New()
	// Google publishes SHA-1 for the pinned command-line tools archives.
	if len(d.digest) == sha1.Size*2 {
		hash = sha1.New()
	}
	const maxSize = 384 << 20
	n, err := io.Copy(io.MultiWriter(dst, hash), io.LimitReader(src, maxSize+1))
	if err != nil {
		return err
	}
	if n > maxSize || fmt.Sprintf("%x", hash.Sum(nil)) != d.digest {
		return errors.New("archive size or checksum mismatch, download discarded")
	}
	return nil
}

// PublicEnv removes signing passwords from the environment passed to tools
// that do not sign artifacts, including SDK Manager and browser launchers.
func PublicEnv() []string {
	return slices.DeleteFunc(os.Environ(), func(pair string) bool {
		name, _, _ := strings.Cut(pair, "=")
		return strings.EqualFold(name, "HACKURA_SIGNING_PASSWORD") || strings.EqualFold(name, "RDX_DIAGNOSTIC_SIGNING_PASSWORD")
	})
}

func installSDK(ctx context.Context, jdk, sdk string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	cli := filepath.Join(sdk, "cmdline-tools", "latest")
	var cmd *exec.Cmd
	args := []string{"--sdk_root=" + sdk, "platform-tools", "platforms;android-33", "build-tools;32.0.0"}
	if runtime.GOOS == "windows" {
		// Invoke revision 12's Java main class directly. No command interpreter
		// handles SDK paths or arguments containing shell metacharacters.
		cp := filepath.Join(cli, "lib", "sdkmanager-classpath.jar")
		args = append([]string{"-Dcom.android.sdklib.toolsdir=" + cli, "-classpath", cp, "com.android.sdklib.tool.sdkmanager.SdkManagerCli"}, args...)
		cmd = subprocess.CommandContext(ctx, filepath.Join(jdk, "bin", "java.exe"), args...)
	} else {
		cmd = subprocess.CommandContext(ctx, filepath.Join(cli, "bin", "sdkmanager"), args...)
	}
	cmd.Dir = sdk
	cmd.Env = append(PublicEnv(), "JAVA_HOME="+jdk, "ANDROID_HOME="+sdk, "ANDROID_SDK_ROOT="+sdk)
	cmd.Stdin = strings.NewReader(strings.Repeat("y\n", 32))
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("sdkmanager failed (%w). Check internet access or install platform-tools, Platform 33 and Build-Tools 32.0.0 manually", err)
	}
	return nil
}
