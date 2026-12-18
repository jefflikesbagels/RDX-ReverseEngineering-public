package build

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func put(t *testing.T, name, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
}

// This minimal Java app exercises both source directories without private source,
// keys or native code. The mock shared object is just a text file for packaging.
func syntheticProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for path, contents := range map[string]string{
		"usb-helper/AndroidManifest.xml": `<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="com.rdx.fullscreen.usbhelper" android:versionCode="1" android:versionName="test-1">
        <uses-sdk android:minSdkVersion="21" android:targetSdkVersion="22"/><application android:label="@string/app_name"/></manifest>`,
		"usb-helper/source/Test.java":       `class Test extends Shared {}`,
		"src/Test.java":                     "not Java, this must be shadowed by the helper",
		"src/Shared.java":                   "class Shared {}",
		"usb-helper/res/values/strings.xml": `<resources><string name="app_name">Example</string></resources>`,
		"assets/example.txt":                "test data",
		"libs/armeabi-v7a/libtest.so":       "test data",
	} {
		put(t, filepath.Join(root, "app-source", path), contents)
	}
	put(t, filepath.Join(root, "installer", "build-config.json"), "\ufeff"+`{"label":"fixture"}`)
	return root
}

func TestPreparedSources(t *testing.T) {
	root := syntheticProject(t)
	p := project{root: root, source: filepath.Join(root, "app-source"), name: "com.rdx.fullscreen.usbhelper"}
	p.manifest = filepath.Join(p.source, "usb-helper", "AndroidManifest.xml")
	if err := p.ownerFiles(); err != nil {
		t.Fatal(err)
	}
	if len(p.sources) != 2 || !strings.Contains(p.sources[0], "usb-helper") || filepath.Base(p.sources[1]) != "Shared.java" {
		t.Fatal(p.sources)
	}
	if err := p.readManifest(); err != nil {
		t.Fatal(err)
	}
	if p.label != "fixture" || p.version != "test-1" {
		t.Fatalf("label %q version %q", p.label, p.version)
	}
	if err := os.Remove(p.libraries[0]); err != nil {
		t.Fatal(err)
	}
	if p.ownerFiles() == nil {
		t.Error("accepted empty library tree")
	}
}

func TestKeepOwnerKey(t *testing.T) {
	t.Setenv("HACKURA_SIGNING_PASSWORD", "test password")
	t.Setenv("HACKURA_KEYSTORE", "")
	dir := t.TempDir()
	p := project{key: filepath.Join(dir, "owner-signing.p12"), passwordEnv: "HACKURA_SIGNING_PASSWORD"}
	put(t, filepath.Join(dir, "old-signing-file"), "existing")
	if p.checkSigning() == nil {
		t.Fatal("would overwrite a damaged identity")
	}
	put(t, p.key, "original")
	if err := p.checkSigning(); err != nil || p.createKey {
		t.Fatalf("expected signing identity reuse: %v", err)
	}
	if err := copyNew(filepath.Join(dir, "old-signing-file"), p.key); err == nil {
		t.Fatal("replaced existing key")
	}
	b, err := os.ReadFile(p.key)
	if err != nil || string(b) != "original" {
		t.Fatal("changed owner key")
	}
	t.Setenv("HACKURA_SIGNING_PASSWORD", "")
	if p.checkSigning() == nil {
		t.Fatal("accepted a missing password")
	}
}

func TestSigningEnvironment(t *testing.T) {
	t.Setenv("HACKURA_SIGNING_PASSWORD", "owner marker")
	t.Setenv("RDX_DIAGNOSTIC_SIGNING_PASSWORD", "diagnostic marker")
	for _, env := range []string{"", "HACKURA_SIGNING_PASSWORD", "RDX_DIAGNOSTIC_SIGNING_PASSWORD"} {
		cmd := command(context.Background(), env, "example", "--ks-pass", "env:"+env)
		full := strings.Join(cmd.Env, "\n")
		if strings.Contains(full, "owner marker") != (env == "HACKURA_SIGNING_PASSWORD") || strings.Contains(full, "diagnostic marker") != (env == "RDX_DIAGNOSTIC_SIGNING_PASSWORD") {
			t.Errorf("leaked an unrelated signing variable to %s", env)
		}
	}
}

func TestDiagnosticAPKChecks(t *testing.T) {
	for _, tt := range []struct {
		extra, dex string
		ok         bool
	}{
		{"", "test", true}, {"assets/example.txt", "test", false}, {"classes.dex", "test", false}, {"", "PRIVATE KEY", false},
	} {
		f, err := os.CreateTemp(t.TempDir(), "synthetic")
		if err != nil {
			t.Fatal(err)
		}
		z := zip.NewWriter(f)
		for _, path := range []string{"AndroidManifest.xml", "classes.dex", tt.extra} {
			if path == "" {
				continue
			}
			w, err := z.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = w.Write([]byte(tt.dex)); err != nil {
				t.Fatal(err)
			}
		}
		if err = z.Close(); err != nil {
			t.Fatal(err)
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err = archive(f.Name(), true); (err == nil) != tt.ok {
			t.Errorf("archive validation %+v: %v", tt, err)
		}
	}
}
