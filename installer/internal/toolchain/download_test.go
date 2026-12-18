package toolchain

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Intercept every HTTP request in these sequential tests, including retries.
func intercept(t *testing.T, f roundTrip) {
	t.Helper()
	previous := http.DefaultTransport
	http.DefaultTransport = f
	t.Cleanup(func() { http.DefaultTransport = previous })
}

func TestPlatformToolsPins(t *testing.T) {
	for platform, suffix := range map[string]string{"linux": "linux", "windows": "win"} {
		pin := packages[platform].adb
		if pin.url != "https://dl.google.com/android/repository/platform-tools_r37.0.3-"+suffix+".zip" || len(pin.digest) != 64 {
			t.Fatalf("expected a versioned Google ZIP with SHA-256: %v", pin)
		}
	}
}

func TestSetupADBOnly(t *testing.T) {
	root, cache := t.TempDir(), t.TempDir()
	t.Setenv("PATH", root)
	t.Setenv("LOCALAPPDATA", cache)
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("HOME", root)
	for _, name := range []string{"ANDROID_HOME", "ANDROID_SDK_ROOT", "JAVA_HOME"} {
		t.Setenv(name, "")
	}
	pkg, ok := packages[runtime.GOOS]
	if !ok || runtime.GOARCH != "amd64" || onNix() || Discover(root).ADB != "" {
		t.Skip("needs a platform supporting downloads with no pre-existing ADB")
	}
	var zipData bytes.Buffer
	z := zip.NewWriter(&zipData)
	for _, name := range []string{executable("adb"), "AdbWinApi.dll", "AdbWinUsbApi.dll"} {
		h := &zip.FileHeader{Name: "platform-tools/" + name}
		h.SetMode(0755)
		entry, err := z.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(entry, "fixture"); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { packages[runtime.GOOS] = pkg })
	fixture := pkg
	fixture.adb.digest = fmt.Sprintf("%x", sha256.Sum256(zipData.Bytes()))
	packages[runtime.GOOS] = fixture
	var calls int
	intercept(t, func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != pkg.adb.url {
			t.Fatalf("unexpected Java or SDK download: %v", r.URL)
		}
		if calls == 1 {
			return &http.Response{StatusCode: 503, Body: http.NoBody}, nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(zipData.Bytes())), ContentLength: int64(zipData.Len())}, nil
	})
	var activity []string
	err := SetupADB(context.Background(), root, func(s string) { activity = append(activity, s) })
	if err != nil {
		t.Fatal(err)
	}
	events := strings.Join(activity, " ")
	if !strings.Contains(events, "Retrying") || !strings.Contains(events, "100%") {
		t.Fatalf("missing retry or progress: %s", events)
	}
	want := filepath.Join(cache, "hackura", platformToolsDir, executable("adb"))
	if tools := Discover(root); tools.ADB != want {
		t.Fatalf("wrong ADB after setup: %v", tools)
	}
	if err := SetupADB(context.Background(), root, nil); err != nil || calls != 2 {
		t.Fatalf("unexpected repeat download: %v, calls=%d", err, calls)
	}
	files, err := os.ReadDir(filepath.Join(cache, "hackura"))
	if err != nil || len(files) != 1 || files[0].Name() != platformToolsDir || os.Getenv("PATH") != root {
		t.Errorf("unexpected cache or system changes: %v, %v", files, err)
	}
	if runtime.GOOS == "windows" {
		if err := os.Remove(filepath.Join(filepath.Dir(want), "AdbWinUsbApi.dll")); err != nil {
			t.Fatal(err)
		}
		if Discover(root).ADB != "" {
			t.Fatal("incomplete Windows cache was accepted")
		}
	}
}

func TestRejectUnverifiedDownloads(t *testing.T) {
	for _, tc := range []struct {
		url            string
		code, requests int
	}{
		{"http://example.invalid/unsafe.zip", 200, 0},
		{"https://example.invalid/permanent.zip", 404, 1},
		{"https://example.invalid/wrong-hash.zip", 200, 1},
	} {
		t.Run(tc.url, func(t *testing.T) {
			calls := 0
			intercept(t, func(*http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: tc.code, Body: http.NoBody}, nil
			})
			dir := t.TempDir()
			d := download{tc.url, strings.Repeat("0", 64)}
			err := d.install(context.Background(), filepath.Join(dir, "stage"), func(s string) { t.Log(s) })
			if err == nil || calls != tc.requests {
				t.Fatalf("unsafe result: %v, calls=%d", err, calls)
			}
			if files, err := os.ReadDir(dir); err != nil || len(files) != 1 || files[0].Name() != "stage" {
				t.Errorf("left download behind: %v, %v", files, err)
			}
		})
	}
}

func TestCancellationDuringRetry(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	intercept(t, func(*http.Request) (*http.Response, error) {
		calls++
		return nil, io.ErrUnexpectedEOF
	})
	err := packages["windows"].adb.install(ctx, t.TempDir(), func(string) { cancel() })
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("retry ignored cancellation: %v, calls=%d", err, calls)
	}
}

func TestNixSkipsPlatformToolsDownload(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux only")
	}
	t.Setenv("JAVA_HOME", "/nix/store/missing")
	t.Setenv("ANDROID_HOME", "")
	t.Setenv("ANDROID_SDK_ROOT", "")
	t.Setenv("PATH", "")
	intercept(t, func(*http.Request) (*http.Response, error) { t.Fatal("unexpected network request"); return nil, nil })
	if err := SetupADB(context.Background(), t.TempDir(), nil); err == nil || !strings.Contains(err.Error(), "Nix") {
		t.Fatalf("expected Nix guidance, got %v", err)
	}
}

// Start with a working ADB and JDK, then supply just the two static archives.
// An interrupted second download must leave no incomplete SDK in the cache.
func TestSetupDirectSDK(t *testing.T) {
	root, cache := t.TempDir(), t.TempDir()
	jdk := filepath.Join(root, "Java Home")
	for _, name := range []string{"java", "jar", "javac", "keytool"} {
		stub(t, filepath.Join(jdk, "bin", executable(name)))
	}
	stub(t, filepath.Join(root, executable("adb")))
	t.Setenv("PATH", root)
	t.Setenv("HOME", root)
	t.Setenv("JAVA_HOME", jdk)
	t.Setenv("ANDROID_HOME", "")
	t.Setenv("ANDROID_SDK_ROOT", "")
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("LOCALAPPDATA", cache)
	pkg, ok := packages[runtime.GOOS]
	if !ok || runtime.GOARCH != "amd64" || onNix() || Discover(root).SDK != "" {
		t.Skip("needs a platform supporting downloads with no complete SDK")
	}
	fixtures := make(map[string][]byte)
	pin := func(url string, names ...string) download {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		for _, name := range names {
			h := &zip.FileHeader{Name: "android/" + name}
			h.SetMode(0755)
			entry, err := z.CreateHeader(h)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = io.WriteString(entry, "fixture"); err != nil {
				t.Fatal(err)
			}
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		fixtures[url] = b.Bytes()
		return download{url, fmt.Sprintf("%x", sha256.Sum256(b.Bytes()))}
	}
	platform := android33
	t.Cleanup(func() { packages[runtime.GOOS] = pkg; android33 = platform })
	android33 = pin(platform.url, "android.jar")
	testPkg := pkg
	testPkg.buildTools = pin(pkg.buildTools.url, executable("aapt"), executable("zipalign"), "lib/d8.jar", "lib/apksigner.jar")
	packages[runtime.GOOS] = testPkg
	calls := 0
	intercept(t, func(req *http.Request) (*http.Response, error) {
		calls++
		data, ok := fixtures[req.URL.String()]
		if !ok {
			t.Fatalf("unexpected request %s", req.URL)
		}
		if calls == 2 {
			data = []byte("bad archive")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data)), ContentLength: int64(len(data))}, nil
	})
	if err := Setup(context.Background(), root, nil); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("expected checksum failure: %v", err)
	}
	want := filepath.Join(cache, "hackura", "sdk")
	if _, err := os.Stat(want); !os.IsNotExist(err) {
		t.Fatalf("published incomplete SDK: %v", err)
	}
	for i := 0; i < 2; i++ {
		if err := Setup(context.Background(), root, nil); err != nil {
			t.Fatal(err)
		}
		if got := Discover(root); got.SDK != want || got.JavaHome != jdk || got.ADB != filepath.Join(root, executable("adb")) {
			t.Fatalf("unexpected tools %+v", got)
		}
	}
	if calls != 4 {
		t.Fatalf("unexpected number of downloads: %d", calls)
	}
}
