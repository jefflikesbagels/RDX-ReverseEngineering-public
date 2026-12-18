package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func testReceiverFiles(complete bool) fstest.MapFS {
	files := fstest.MapFS{
		projectManifest:                     {Data: []byte(`<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="com.rdx.fullscreen.usbhelper" android:versionName="test-1"/>`)},
		"src/pkg/Shared.java":               {Data: []byte("class Shared {}")},
		"usb-helper/source/pkg/Test.java":   {Data: []byte("class Test {}")},
		"usb-helper/res/values/strings.xml": {Data: []byte("<resources/>")},
	}
	if complete {
		// Synthetic bytes only, sufficient to check required path membership.
		files["assets/private-test-material/platform.creds"] = &fstest.MapFile{Data: []byte("dummy asset")}
		files["libs/armeabi-v7a/libautoreceiver_jni.so"] = &fstest.MapFile{Data: []byte("dummy library")}
	}
	return files
}

func testReceiverBundle(t *testing.T, complete bool) []byte {
	t.Helper()
	return bundleForTest(t, testReceiverFiles(complete))
}

func bundleForTest(t *testing.T, files fs.FS) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	if err := w.AddFS(files); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestBundledProjectLifecycle(t *testing.T) {
	home := t.TempDir()
	public := testReceiverBundle(t, false)
	root, status, err := prepareBundledProject(home, public)
	if err != nil || status.Ready || !status.Source || status.Version != "test-1" || len(status.Missing) != 2 {
		t.Fatalf("bundled source: %+v, %v", status, err)
	}
	if want := filepath.Join(home, "Receiver", fmt.Sprintf("%x", sha256.Sum256(public))); root != want {
		t.Fatalf("root %q, want %q", root, want)
	}
	report := filepath.Join(root, "report.txt")
	if err := os.WriteFile(report, []byte("retained"), 0600); err != nil {
		t.Fatal(err)
	}
	if again, _, err := prepareBundledProject(home, public); err != nil || again != root {
		t.Fatalf("restart: %s %v", again, err)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 2 {
		t.Fatal("unchanged restart left redundant copies")
	}
	updated := testReceiverBundle(t, true)
	other, status, err := prepareBundledProject(home, updated)
	if err != nil || other == root || !status.Ready || !status.Source || status.Missing == nil || len(status.Missing) != 0 {
		t.Fatalf("updated project: %+v, %v", status, err)
	}
	if _, err := verifyBundledProject(root, updated); err == nil {
		t.Fatal("old project matched new bundle")
	}
	if old, err := verifyBundledProject(root, public); err != nil || old.Ready {
		t.Fatal("old source changed")
	}
	if current, err := verifyBundledProject(other, updated); err != nil || !current.Ready {
		t.Fatal("new source failed verification")
	}
	if got, err := os.ReadFile(report); err != nil || string(got) != "retained" {
		t.Fatal("lost previous report")
	}
}

func TestBundledProjectDetectsAndPreservesChanges(t *testing.T) {
	for _, name := range []string{"src/pkg/Shared.java", "src/pkg/Extra.java", "usb-helper/source/Extra.java", "libs/armeabi-v7a/unlisted.so", "assets/unlisted.txt", projectManifest} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			data := testReceiverBundle(t, true)
			root, _, err := prepareBundledProject(home, data)
			if err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(root, "app-source", name)
			if err := os.WriteFile(target, []byte("external edit"), 0600); err != nil {
				t.Fatal(err)
			}
			if s, err := verifyBundledProject(root, data); !errors.Is(err, errReceiverChanged) || s.Ready {
				t.Fatal("unlisted input or changed file accepted")
			}
			if _, s, err := prepareBundledProject(home, data); err != nil || !s.Ready {
				t.Fatalf("restore: %+v, %v", s, err)
			}
			backups, err := filepath.Glob(filepath.Join(root, ".receiver-*/previous", name))
			if err != nil || len(backups) != 1 {
				t.Fatal("external file lost")
			}
			if old, err := os.ReadFile(backups[0]); err != nil || string(old) != "external edit" {
				t.Fatal("backup changed")
			}
			if s, err := verifyBundledProject(root, data); err != nil || !s.Ready {
				t.Fatal("restored bundle failed verification")
			}
		})
	}
}

func TestMissingOrRedirectedSource(t *testing.T) {
	home := t.TempDir()
	data := testReceiverBundle(t, true)
	root, _, err := prepareBundledProject(home, data)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "app-source", "src/pkg/Shared.java")
	moved := filepath.Join(root, "moved.java")
	if err := os.Rename(file, moved); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyBundledProject(root, data); err == nil {
		t.Fatal("missing source accepted")
	}
	if err := os.Symlink(moved, file); err != nil {
		t.Skip(err)
	}
	if _, err := verifyBundledProject(root, data); err == nil {
		t.Fatal("linked source accepted")
	}
	if _, _, err := prepareBundledProject(home, data); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(file); err != nil || !info.Mode().IsRegular() {
		t.Fatal("linked file not restored")
	}
	redirected := t.TempDir()
	if err := os.Symlink(filepath.Join(home, "Receiver"), filepath.Join(redirected, "Receiver")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := prepareBundledProject(redirected, data); err == nil {
		t.Fatal("redirected workspace accepted")
	}
	if _, err := verifyBundledProject(filepath.Join(redirected, "Receiver", filepath.Base(root)), data); err == nil {
		t.Fatal("redirected workspace verified")
	}
}

func TestIncompleteBundleCannotBeCompletedByLocalFiles(t *testing.T) {
	home := t.TempDir()
	public := testReceiverBundle(t, false)
	root, _, err := prepareBundledProject(home, public)
	if err != nil {
		t.Fatal(err)
	}
	files := testReceiverFiles(true)
	for name := range testReceiverFiles(false) {
		delete(files, name)
	}
	if err := os.CopyFS(filepath.Join(root, "app-source"), files); err != nil {
		t.Fatal(err)
	}
	if s, err := verifyBundledProject(root, public); err == nil || s.Ready {
		t.Fatal("local files changed readiness")
	}
	if _, s, err := prepareBundledProject(home, public); err != nil || s.Ready || len(s.Missing) != 2 {
		t.Fatal("local files survived restart")
	}
}

func TestBundleRequiresMatchingReceiverComponents(t *testing.T) {
	files := testReceiverFiles(false)
	files["assets/example.txt"] = &fstest.MapFile{Data: []byte("unrelated")}
	files["libs/armeabi-v7a/libunrelated.so"] = &fstest.MapFile{Data: []byte("unrelated")}
	_, status, err := prepareBundledProject(t.TempDir(), bundleForTest(t, files))
	if err != nil || !status.Source || status.Ready || len(status.Missing) != 2 {
		t.Fatalf("unrelated inputs changed readiness: %+v, %v", status, err)
	}
}

func TestInvalidReceiverBundle(t *testing.T) {
	files := testReceiverFiles(true)
	delete(files, projectManifest)
	for _, data := range [][]byte{[]byte("invalid"), bundleForTest(t, files)} {
		if _, s, err := prepareBundledProject(t.TempDir(), data); err == nil || s.Ready {
			t.Fatal("invalid source accepted")
		}
	}
}
