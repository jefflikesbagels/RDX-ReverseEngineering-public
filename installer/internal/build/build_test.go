package build

import (
	"archive/zip"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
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

func TestPublicSourceIsSeparateFromSigningAndKitMetadata(t *testing.T) {
	root := syntheticProject(t)
	source := filepath.Join(root, "app-source")
	for _, tree := range []string{"assets", "libs"} {
		if err := os.Rename(filepath.Join(source, tree), filepath.Join(root, tree)); err != nil {
			t.Fatal(err)
		}
	}
	put(t, filepath.Join(root, "installer", "build-config.json"), "invalid kit metadata")
	p := project{root: root, source: source, name: "com.rdx.fullscreen.usbhelper",
		manifest: filepath.Join(source, "usb-helper", "AndroidManifest.xml"), sourceOnly: true}
	if err := p.ownerFiles(); err != nil || len(p.sources) != 2 || len(p.libraries) != 0 {
		t.Fatalf("source-only compilation requires only source and resources: %v", err)
	}
	if err := p.readManifest(); err != nil || p.label != "test-1" {
		t.Fatalf("source check read kit metadata: %v", err)
	}
	p.sourceOnly = false
	p.signing = &Signing{}
	if err := p.readManifest(); err != nil || p.label != "test-1" {
		t.Fatalf("managed signing read kit metadata: %v", err)
	}
	if p.ownerFiles() == nil {
		t.Fatal("managed APK build accepted missing runtime inputs")
	}
	p.signing = nil
	if p.readManifest() == nil || p.ownerFiles() == nil {
		t.Fatal("legacy build ignored malformed kit metadata or missing inputs")
	}
}

func TestHybridRequiresPowerShell(t *testing.T) {
	for _, path := range []string{"", "pwsh", filepath.Join("local", "pwsh")} {
		err := CompileSourceHybrid(context.Background(), "project", "java", "sdk", path, nil)
		if err == nil || !strings.Contains(err.Error(), "PowerShell") {
			t.Fatalf("accepted unspecified or relative compiler driver %q: %v", path, err)
		}
	}
}

func TestHybridCompilerInput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell to inspect the compiler process input")
	}
	dir := t.TempDir()
	driver := filepath.Join(dir, "pwsh")
	const capture = `#!/bin/sh
cat > input.json
printf 'javac\njar\nd8\ndone\n'
`
	if err := os.WriteFile(driver, []byte(capture), 0700); err != nil {
		t.Fatal(err)
	}
	p := &project{
		pwsh: driver, java: dir, tools: dir, platform: filepath.Join(dir, "android.jar"),
		sources:   []string{filepath.Join(dir, "Receiver.java")},
		libraries: []string{"private-library"}, key: "private-key", alias: "private-alias",
		signing: &Signing{KeyPath: "private-key", Alias: "private-alias", Password: "private-password"},
	}
	r := run{project: p, dir: dir}
	if err := r.compileDex(context.Background()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "input.json"))
	if err != nil {
		t.Fatal(err)
	}
	var input map[string]json.RawMessage
	if strings.Contains(string(data), "private-") || json.Unmarshal(data, &input) != nil {
		t.Fatal("private or malformed compiler input")
	}
	for _, name := range []string{"javac", "jar", "java", "d8", "platform", "sources", "sourceOnly"} {
		if _, ok := input[name]; !ok {
			t.Fatalf("compiler input missing %s", name)
		}
		delete(input, name)
	}
	if len(input) != 0 {
		t.Fatal("unexpected fields in compiler input")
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

func TestManagedSigningNeverFallsBack(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "managed.p12")
	put(t, key, "existing")
	put(t, filepath.Join(dir, "empty"), "")
	t.Setenv("HACKURA_KEYSTORE", key)
	t.Setenv("HACKURA_KEY_ALIAS", "cli")
	t.Setenv("HACKURA_SIGNING_PASSWORD", "cli password")
	for _, s := range []Signing{
		{}, {"relative", "alias", "secret"}, {dir, "alias", "secret"},
		{filepath.Join(dir, "empty"), "alias", "secret"},
		{filepath.Join(dir, "missing"), "alias", "secret"},
		{key, " ", "secret"}, {key, "alias", ""}, {key, "alias", "bad\npassword"},
	} {
		p := project{signing: &s}
		if p.checkSigning() == nil || p.createKey {
			t.Fatal("invalid managed identity accepted or replaced")
		}
	}
	s := Signing{key, "alias", "secret"}
	if b, err := json.Marshal(s); err != nil || string(b) != "{}" {
		t.Fatal("managed credentials are serializable")
	}
	if err := (Config{Diagnostic: true, Signing: &s}).Check(); err == nil {
		t.Fatal("managed credentials accepted for diagnostics")
	}
}

func TestManagedSigningProcess(t *testing.T) {
	const password = "one build only"
	if os.Getenv("RDX_TEST_SIGNER") == "1" {
		for _, key := range []string{"HACKURA_KEYSTORE", "HACKURA_KEY_ALIAS", "HACKURA_SIGNING_PASSWORD", "RDX_DIAGNOSTIC_SIGNING_PASSWORD"} {
			if _, ok := os.LookupEnv(key); ok {
				t.Fatal("inherited a global signing variable")
			}
		}
		if strings.Contains(strings.Join(os.Args, " "), password) || strings.Contains(strings.Join(os.Environ(), "\n"), password) {
			t.Fatal("managed password escaped standard input")
		}
		input, err := io.ReadAll(os.Stdin)
		if err != nil || string(input) != password+"\n" {
			t.Fatal("unexpected signer input")
		}
		// Even an echoing signer must not put the secret on disk.
		os.Stdout.Write(input)
		os.Stderr.Write(input)
		return
	}
	t.Setenv("RDX_TEST_SIGNER", "1")
	t.Setenv("HACKURA_KEYSTORE", "cli path")
	t.Setenv("HACKURA_KEY_ALIAS", "cli alias")
	t.Setenv("HACKURA_SIGNING_PASSWORD", "cli password")
	t.Setenv("RDX_DIAGNOSTIC_SIGNING_PASSWORD", "diagnostic password")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	r := run{project: &project{signing: &Signing{Password: password}}, dir: t.TempDir(), log: func(line string) {
		if line != "sign" {
			t.Fatal("unexpected progress detail")
		}
	}}
	if err := r.step(context.Background(), "sign", exe, "-test.run=^TestManagedSigningProcess$"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.dir, "sign.log")); !os.IsNotExist(err) {
		t.Fatal("managed signer output was logged")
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
