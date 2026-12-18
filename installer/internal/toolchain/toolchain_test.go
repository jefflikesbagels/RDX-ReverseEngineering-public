package toolchain

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func stub(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
}

func TestIndependentDiscovery(t *testing.T) {
	root := t.TempDir()
	jdk, sdk := filepath.Join(root, "Java Home"), filepath.Join(root, "Android SDK")
	t.Setenv("JAVA_HOME", jdk)
	t.Setenv("ANDROID_HOME", sdk)
	t.Setenv("ANDROID_SDK_ROOT", "")
	t.Setenv("PATH", root)
	for _, tool := range []string{"java", "jar", "javac", "keytool"} {
		stub(t, filepath.Join(jdk, "bin", executable(tool)))
	}
	stub(t, sdkADB(sdk))
	if d := Discover(root); d.ADB != sdkADB(sdk) || d.JavaHome != jdk || d.SDK == sdk {
		t.Fatalf("incomplete SDK: %+v", d)
	}
	for _, p := range []string{"lib/d8.jar", "lib/apksigner.jar", executable("aapt"), executable("zipalign")} {
		stub(t, filepath.Join(sdk, "build-tools", "32.0.0", p))
	}
	stub(t, filepath.Join(sdk, "platforms", "android-33", "android.jar"))
	if err := os.WriteFile(filepath.Join(jdk, "release"), []byte("JAVA_VERSION=\"17.0.1\"\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if d := Discover(root); d.JavaHome != jdk || d.SDK != sdk || d.ADB != sdkADB(sdk) {
		t.Fatalf("complete SDK: %+v", d)
	}
	if err := os.WriteFile(filepath.Join(jdk, "release"), []byte("JAVA_VERSION=\"21.0.1\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if jdk17(jdk) {
		t.Error("wrong JDK accepted")
	}
}

func TestManagedDiscoveryIgnoresWorkingDirectory(t *testing.T) {
	root := t.TempDir()
	original, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(original); err != nil {
			t.Error(err)
		}
	})
	jdk, sdk := "prereqs/jdk17", "prereqs/android-sdk"
	if runtime.GOOS == "windows" {
		jdk, sdk = "installer/prereqs/jdk", "installer/prereqs/sdk"
		stub(t, "installer/adb/adb.exe")
	}
	for _, tool := range []string{"java", "jar", "javac", "keytool"} {
		stub(t, filepath.Join(jdk, "bin", executable(tool)))
	}
	for _, tool := range []string{"lib/d8.jar", "lib/apksigner.jar", executable("aapt"), executable("zipalign")} {
		stub(t, filepath.Join(sdk, "build-tools", "32.0.0", tool))
	}
	stub(t, filepath.Join(sdk, "platforms", "android-33", "android.jar"))
	stub(t, sdkADB(sdk))
	stub(t, executable("pwsh"))
	// Even if relative PATH lookup is enabled, reject it before resolving
	// links that would otherwise turn the relative JDK into an absolute one.
	if runtime.GOOS != "windows" {
		if err := os.Symlink(filepath.Join(root, jdk, "bin", "javac"), "javac"); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GODEBUG", "execerrdot=0")
	t.Setenv("PATH", "."+string(os.PathListSeparator)+filepath.Join(sdk, "platform-tools"))
	t.Setenv("JAVA_HOME", jdk)
	t.Setenv("ANDROID_HOME", sdk)
	t.Setenv("ANDROID_SDK_ROOT", sdk)
	for _, project := range []string{"", "."} {
		d := Discover(project)
		for _, tool := range []string{d.JavaHome, d.SDK, d.ADB, d.PowerShell} {
			if tool != "" && (!filepath.IsAbs(tool) || strings.HasPrefix(tool, root+string(os.PathSeparator))) {
				t.Fatalf("Discover(%q) selected local tool %s", project, tool)
			}
		}
	}
}

func TestPackagePinsAndChecksum(t *testing.T) {
	for os, pkg := range packages {
		for _, pin := range []download{pkg.adb, pkg.jdk, pkg.buildTools, android33} {
			if !strings.HasPrefix(pin.url, "https://") || len(pin.digest) != sha256.Size*2 {
				t.Fatalf("expected HTTPS and SHA-256 for %s", pin.url)
			}
		}
		if !strings.HasSuffix(pkg.buildTools.url, "build-tools_r32-"+os+".zip") {
			t.Fatalf("unexpected Build-Tools archive for %s", os)
		}
	}
	input := "example"
	d := download{digest: fmt.Sprintf("%x", sha256.Sum256([]byte(input)))}
	if err := d.verify(io.Discard, strings.NewReader(input)); err != nil {
		t.Fatal(err)
	}
	if err := d.verify(io.Discard, strings.NewReader("changed")); err == nil {
		t.Fatal("corrupt archive accepted")
	}
}

func TestZIPPaths(t *testing.T) {
	for _, name := range []string{"tools/bin/sdkmanager", "tools/../escape", "tools/../../escape", "/absolute", "tools/C:/escaped", "tools/..\\bad", "tools/link"} {
		t.Run(name, func(t *testing.T) {
			f, err := os.CreateTemp(t.TempDir(), "tools-")
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			z := zip.NewWriter(f)
			h := zip.FileHeader{Name: name}
			h.SetMode(0755)
			if name == "tools/link" {
				h.SetMode(os.ModeSymlink | 0777)
			}
			entry, err := z.CreateHeader(&h)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = entry.Write([]byte("placeholder")); err != nil {
				t.Fatal(err)
			}
			if err = z.Close(); err != nil {
				t.Fatal(err)
			}
			for layout, expected := range map[archiveLayout]string{wrapped: "bin/sdkmanager", flat: "tools/bin/sdkmanager"} {
				dest := t.TempDir()
				err = extract(context.Background(), f, dest, false, layout)
				if name == "tools/bin/sdkmanager" {
					if err != nil || !available(filepath.Join(dest, expected), true) {
						t.Fatalf("regular file not extracted: %v", err)
					}
				} else if err == nil {
					t.Fatal("unsafe entry accepted")
				}
			}
		})
	}
}

func TestTARSkipsLinks(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "jdk-")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	w := tar.NewWriter(gz)
	if err = w.WriteHeader(&tar.Header{Name: "jdk/bin", Typeflag: tar.TypeSymlink, Linkname: "../outside"}); err != nil {
		t.Fatal(err)
	}
	if err = w.WriteHeader(&tar.Header{Name: "jdk/bin/java", Typeflag: tar.TypeReg, Mode: 0755}); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	if err = gz.Close(); err != nil {
		t.Fatal(err)
	}
	for layout, expected := range map[archiveLayout]string{wrapped: "bin", flat: "jdk/bin"} {
		if _, err = f.Seek(0, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		dest := t.TempDir()
		if err = extract(context.Background(), f, dest, true, layout); err != nil {
			t.Fatal(err)
		}
		if st, err := os.Lstat(filepath.Join(dest, expected)); err != nil || !st.IsDir() {
			t.Fatal("link was recreated")
		}
		if !available(filepath.Join(dest, expected, "java"), true) {
			t.Error("missing regular file")
		}
	}
}

func TestPublicEnv(t *testing.T) {
	t.Setenv("HACKURA_SIGNING_PASSWORD", "placeholder")
	t.Setenv("RDX_DIAGNOSTIC_SIGNING_PASSWORD", "placeholder")
	t.Setenv("hackura_signing_password", "placeholder")
	t.Setenv("JAVA_HOME", "placeholder")
	found := false
	for _, entry := range PublicEnv() {
		if entry == "JAVA_HOME=placeholder" {
			found = true
		}
		if strings.HasSuffix(strings.ToUpper(entry), "_SIGNING_PASSWORD=PLACEHOLDER") {
			t.Error("signing password passed to subprocess")
		}
	}
	if !found {
		t.Error("JAVA_HOME lost")
	}
}

func TestPublishDoesNotClobber(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "staged"), filepath.Join(dir, "cached")
	stub(t, filepath.Join(src, "one"))
	if err := publish(src, dst); err != nil {
		t.Fatal(err)
	}
	stub(t, filepath.Join(src, "two"))
	if err := publish(src, dst); err == nil {
		t.Fatal("existing cache replaced")
	}
	if !available(filepath.Join(dst, "one"), false) {
		t.Error("existing cache was changed")
	}
}

func TestPartialSDKAndADBOnPath(t *testing.T) {
	dir := t.TempDir()
	adb := filepath.Join(dir, executable("adb"))
	stub(t, adb)
	t.Setenv("ANDROID_HOME", filepath.Join(dir, "partial"))
	t.Setenv("ANDROID_SDK_ROOT", "")
	t.Setenv("PATH", dir)
	t.Setenv("JAVA_HOME", "/nix/store/missing")
	// An explicitly set but incomplete Android SDK should not hide a working
	// adb on PATH on a machine without any other local installation.
	if onNix() && Discover(dir).ADB != adb {
		t.Error("missing independent adb")
	}
}
