// Package toolchain discovers local Android development tools. Only the
// explicit setup actions may download or execute anything.
package toolchain

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type Tools struct {
	JavaHome, SDK, ADB, PowerShell string
}

func executable(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func available(name string, executable bool) bool {
	st, err := os.Stat(name)
	return err == nil && st.Mode().IsRegular() && (!executable || runtime.GOOS == "windows" || st.Mode()&0111 != 0)
}

func jdk17(home string) bool {
	for _, name := range []string{"java", "javac", "jar", "keytool"} {
		if !available(filepath.Join(home, "bin", executable(name)), true) {
			return false
		}
	}
	// Some wrapped JDKs omit release. The build also checks javac -version.
	name := filepath.Join(home, "release")
	st, err := os.Stat(name)
	if err != nil {
		return os.IsNotExist(err)
	}
	if !st.Mode().IsRegular() || st.Size() > 1<<20 {
		return false
	}
	release, err := os.ReadFile(name)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(release), "\n") {
		if v, found := strings.CutPrefix(line, "JAVA_VERSION="); found {
			major, _, _ := strings.Cut(strings.Trim(v, "\r\""), ".")
			return major == "17"
		}
	}
	return false
}

func sdkReady(sdk string) bool {
	bt := filepath.Join(sdk, "build-tools", "32.0.0")
	return available(filepath.Join(sdk, "platforms", "android-33", "android.jar"), false) &&
		available(filepath.Join(bt, executable("aapt")), true) &&
		available(filepath.Join(bt, executable("zipalign")), true) &&
		available(filepath.Join(bt, "lib", "d8.jar"), false) &&
		available(filepath.Join(bt, "lib", "apksigner.jar"), false)
}

func onNix() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	if _, err := os.Stat("/etc/NIXOS"); err == nil {
		return true
	}
	for _, k := range []string{"ANDROID_HOME", "ANDROID_SDK_ROOT", "JAVA_HOME"} {
		if strings.HasPrefix(os.Getenv(k), "/nix/store/") {
			return true
		}
	}
	return false
}

func first(paths []string, valid func(string) bool) string {
	for _, p := range paths {
		if filepath.IsAbs(p) && valid(p) {
			return filepath.Clean(p)
		}
	}
	return ""
}

func sdkADB(sdk string) string {
	if sdk == "" {
		return ""
	}
	return filepath.Join(sdk, "platform-tools", executable("adb"))
}

// ADB on Windows needs both USB libraries in its own directory. Never use a
// partial standalone cache, even if adb.exe itself is present.
func standaloneADB(dir string) string {
	if runtime.GOOS == "windows" {
		for _, dll := range []string{"AdbWinApi.dll", "AdbWinUsbApi.dll"} {
			if !available(filepath.Join(dir, dll), false) {
				return ""
			}
		}
	}
	adb := filepath.Join(dir, executable("adb"))
	if !available(adb, true) {
		return ""
	}
	return adb
}

// Discover never runs a binary. ADB is sufficient for the read-only checks,
// even if no JDK or build tools are installed. Only an explicit absolute
// project root opts into legacy tester-kit tools. Managed builds pass "".
func Discover(root string) Tools {
	java := []string{os.Getenv("JAVA_HOME")}
	sdks := []string{os.Getenv("ANDROID_HOME"), os.Getenv("ANDROID_SDK_ROOT")}
	var adb []string
	// Check before resolving links so a relative PATH entry cannot select
	// a JDK via a symlink in the current directory.
	if javac, err := exec.LookPath(executable("javac")); err == nil && filepath.IsAbs(javac) {
		if dest, err := filepath.EvalSymlinks(javac); err == nil {
			java = append(java, filepath.Dir(filepath.Dir(dest)))
		}
	}
	if !onNix() {
		if runtime.GOOS == "windows" {
			if dir := os.Getenv("LOCALAPPDATA"); dir != "" {
				sdks = append(sdks, filepath.Join(dir, "Android", "Sdk"))
			}
			if dir := os.Getenv("ProgramFiles"); filepath.IsAbs(dir) {
				for _, vendor := range []string{"Eclipse Adoptium", "Microsoft", "Java", "Amazon Corretto", "Android/Android Studio"} {
					dirs, _ := filepath.Glob(filepath.Join(dir, vendor, "j*"))
					java = append(java, dirs...)
				}
			}
			if filepath.IsAbs(root) {
				java = append(java, filepath.Join(root, "installer", "prereqs", "jdk"))
				sdks = append(sdks, filepath.Join(root, "installer", "prereqs", "sdk"))
				adb = append(adb, filepath.Join(root, "installer", "adb", "adb.exe"))
			}
		} else {
			if home, err := os.UserHomeDir(); err == nil {
				sdks = append(sdks, filepath.Join(home, "Android", "Sdk"))
			}
			dirs, _ := filepath.Glob("/usr/lib/jvm/*17*")
			java = append(java, dirs...)
			sdks = append(sdks, "/opt/android-sdk")
			if filepath.IsAbs(root) {
				java = append(java, filepath.Join(root, "prereqs", "jdk17"))
				sdks = append(sdks, filepath.Join(root, "prereqs", "android-sdk"))
			}
		}
		if cache, err := os.UserCacheDir(); err == nil {
			java = append(java, filepath.Join(cache, "hackura", "jdk17"))
			sdks = append(sdks, filepath.Join(cache, "hackura", "sdk"))
		}
	} else if sdk := cachedNixSDK(nixSDKRoot()); sdk != "" {
		sdks = append(sdks, sdk)
	}
	tools := Tools{JavaHome: first(java, jdk17), SDK: first(sdks, sdkReady), PowerShell: findPowerShell()}
	adb = append([]string{sdkADB(tools.SDK)}, adb...)
	for _, sdk := range sdks {
		adb = append(adb, sdkADB(sdk))
	}
	if path, err := exec.LookPath(executable("adb")); err == nil && filepath.IsAbs(path) {
		adb = append(adb, path)
	}
	tools.ADB = first(adb, func(p string) bool { return available(p, true) })
	if tools.ADB == "" && !onNix() {
		if cache, err := os.UserCacheDir(); err == nil && filepath.IsAbs(cache) {
			tools.ADB = standaloneADB(filepath.Join(cache, "hackura", platformToolsDir))
		}
	}
	return tools
}
