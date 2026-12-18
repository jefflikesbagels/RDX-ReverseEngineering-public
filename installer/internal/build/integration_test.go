package build

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Compare the actual DEX output of both compiler drivers. The fixture tests
// the original helper-source precedence rule and has no projection runtime.
func TestHybridCompilerIntegration(t *testing.T) {
	if os.Getenv("RDX_TEST_ANDROID_BUILD") != "1" {
		t.Skip("set RDX_TEST_ANDROID_BUILD=1 with JAVA_HOME, ANDROID_HOME and pwsh on PATH")
	}
	pwsh, err := exec.LookPath("pwsh")
	if err != nil {
		t.Skip("PowerShell 7 unavailable")
	}
	ctx := context.Background()
	root := filepath.Join(t.TempDir(), "T400 & [owner] $name's project")
	if err = os.Rename(syntheticProject(t), root); err != nil {
		t.Fatal(err)
	}
	c := Config{Root: root, JavaHome: os.Getenv("JAVA_HOME"), SDK: os.Getenv("ANDROID_HOME")}
	var native string
	for _, driver := range []string{"", pwsh} {
		c.PowerShell = driver
		p, err := c.prepareInputs(ctx, true)
		if err != nil {
			t.Fatal(err)
		}
		var stages []string
		r := run{p, t.TempDir(), func(step string) { stages = append(stages, step) }}
		if err = r.compileDex(ctx); err != nil || !slices.Equal(stages, []string{"javac", "jar", "d8"}) {
			t.Fatalf("compile stages %v: %v", stages, err)
		}
		hash, err := digest(filepath.Join(r.dir, "dex", "classes.dex"))
		if err != nil {
			t.Fatal(err)
		}
		if native == "" {
			native = hash
		} else if native != hash {
			t.Fatal("the PowerShell compiler produced different DEX bytes")
		}
	}
	put(t, filepath.Join(root, "app-source", "src", "Broken.java"), "not-java-private-marker")
	err = CompileSourceHybrid(ctx, root, c.JavaHome, c.SDK, pwsh, nil)
	if err == nil || !strings.Contains(err.Error(), "javac") || strings.Contains(err.Error(), "private-marker") {
		t.Fatalf("expected a private javac failure: %v", err)
	}
}

// Mirror the files used by desktop/cmd/prepare, without requiring generated
// desktop assets, private runtime inputs, a head unit or a signing identity.
func TestPublicSourceIntegration(t *testing.T) {
	if os.Getenv("RDX_TEST_ANDROID_BUILD") != "1" {
		t.Skip("set RDX_TEST_ANDROID_BUILD=1 with JAVA_HOME and ANDROID_HOME to run")
	}
	root := filepath.Join(t.TempDir(), "Receiver project")
	public := os.DirFS(filepath.Join("..", "..", "..", "receiver"))
	if err := fs.WalkDir(public, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !(strings.HasSuffix(name, ".java") || strings.HasSuffix(name, ".xml")) {
			return err
		}
		b, err := fs.ReadFile(public, name)
		if err == nil {
			put(t, filepath.Join(root, "app-source", name), string(b))
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(root, "installer", "build-config.json"), "invalid kit metadata")
	temporary := t.TempDir()
	t.Setenv("TMPDIR", temporary)
	t.Setenv("TMP", temporary)
	t.Setenv("TEMP", temporary)
	t.Setenv("HACKURA_KEYSTORE", filepath.Join(root, "missing.p12"))
	t.Setenv("HACKURA_SIGNING_PASSWORD", "")
	c := Config{Root: root, JavaHome: os.Getenv("JAVA_HOME"), SDK: os.Getenv("ANDROID_HOME")}
	ctx := context.Background()
	check := func(wantFailure string) {
		t.Helper()
		var stages []string
		err := CompileSource(ctx, c.Root, c.JavaHome, c.SDK, func(s string) { stages = append(stages, s) })
		if wantFailure == "" {
			if err != nil || !slices.Equal(stages, []string{"javac", "jar", "d8", "aapt"}) {
				t.Fatalf("public source check %v: %v", stages, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), wantFailure) {
			t.Fatalf("expected a %s failure, got %v", wantFailure, err)
		}
		if dirs, err := filepath.Glob(filepath.Join(temporary, "hackura-source-*")); err != nil || len(dirs) > 0 {
			t.Fatal("temporary source outputs left behind")
		}
		for _, dir := range []string{"build", "owner-key"} {
			if _, err := os.Stat(filepath.Join(root, dir)); !os.IsNotExist(err) {
				t.Fatalf("unexpected output in %s", dir)
			}
		}
	}
	check("")
	if pwsh, lookupErr := exec.LookPath("pwsh"); lookupErr == nil {
		if err := CompileSourceHybrid(ctx, root, c.JavaHome, c.SDK, pwsh, nil); err != nil {
			t.Fatalf("hybrid public source check: %v", err)
		}
	}
	if apk, err := c.Run(ctx, nil); err == nil || apk != "" || !strings.Contains(err.Error(), "assets") {
		t.Fatal("normal APK build did not enforce runtime requirements")
	}
	put(t, filepath.Join(root, "app-source", "usb-helper", "res", "values", "broken.xml"), "<resources><broken")
	check("aapt")
	put(t, filepath.Join(root, "app-source", "src", "Broken.java"), "invalid Java")
	check("javac")
}

// This opt-in test runs a real local JDK and SDK. It uses a disposable signing
// identity and copies only the public Java activity and manifest into a new tree.
func TestDiagnosticIntegration(t *testing.T) {
	if os.Getenv("RDX_TEST_ANDROID_BUILD") != "1" {
		t.Skip("set RDX_TEST_ANDROID_BUILD=1 with JAVA_HOME and ANDROID_HOME to run")
	}
	root := filepath.Join(t.TempDir(), "Test tree")
	app := filepath.Join(root, "diagnostic-app")
	for _, s := range []string{"AndroidManifest.xml", "source/org/rdxresearch/diagnostics/DiagnosticActivity.java"} {
		target := filepath.Join(app, s)
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			t.Fatal(err)
		}
		if err := copyNew(filepath.Join("..", "..", "..", "diagnostic-app", s), target); err != nil {
			t.Fatal(err)
		}
	}
	password := make([]byte, 16)
	if _, err := rand.Read(password); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RDX_DIAGNOSTIC_SIGNING_PASSWORD", hex.EncodeToString(password))
	c := Config{Root: root, JavaHome: os.Getenv("JAVA_HOME"), SDK: os.Getenv("ANDROID_HOME"), Diagnostic: true}
	apk, err := c.Run(context.Background(), func(s string) { t.Log(s) })
	if err != nil {
		t.Fatal(err)
	}
	hash, err := digest(apk)
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		Package, SHA256                      string
		SignatureVerified, AlignmentVerified bool
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(apk), "build.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	if report.Package != "org.rdxresearch.diagnostics" || report.SHA256 != hash || !report.SignatureVerified || !report.AlignmentVerified {
		t.Fatalf("bad report %+v", report)
	}
	p, err := c.prepare(context.Background())
	if err != nil || p.createKey {
		t.Fatalf("expected reuse of the generated key (%v)", err)
	}
}

func TestPreparedBuildIntegration(t *testing.T) {
	if os.Getenv("RDX_TEST_ANDROID_BUILD") != "1" {
		t.Skip("set RDX_TEST_ANDROID_BUILD=1 with JAVA_HOME and ANDROID_HOME to run")
	}
	t.Setenv("HACKURA_KEYSTORE", "")
	t.Setenv("HACKURA_KEY_ALIAS", "")
	password := make([]byte, 16)
	if _, err := rand.Read(password); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HACKURA_SIGNING_PASSWORD", hex.EncodeToString(password))
	c := Config{Root: syntheticProject(t), JavaHome: os.Getenv("JAVA_HOME"), SDK: os.Getenv("ANDROID_HOME")}
	apk, err := c.Run(context.Background(), func(s string) { t.Log(s) })
	if err != nil {
		t.Fatal(err)
	}
	entries, err := archive(apk, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"assets/example.txt", "lib/armeabi-v7a/libtest.so", "resources.arsc"} {
		if !slices.Contains(entries, name) {
			t.Errorf("missing %s", name)
		}
	}

	// Reuse the disposable CLI identity in a fresh managed workspace.
	s := Signing{KeyPath: filepath.Join(c.Root, "owner-key", "owner-signing.p12"),
		Alias: "hackura-owner", Password: hex.EncodeToString(password)}
	before, err := digest(s.KeyPath)
	if err != nil {
		t.Fatal(err)
	}
	cliKey := filepath.Join(c.Root, "does-not-exist")
	t.Setenv("HACKURA_KEYSTORE", cliKey)
	t.Setenv("HACKURA_KEY_ALIAS", "wrong-alias")
	t.Setenv("HACKURA_SIGNING_PASSWORD", "wrong-password")
	c.Root, c.Signing = syntheticProject(t), &s
	// When PowerShell is available, reuse the native build's signing key
	// across the hybrid compile and Go packaging/verification boundary.
	if pwsh, lookupErr := exec.LookPath("pwsh"); lookupErr == nil {
		c.PowerShell = pwsh
	}
	put(t, filepath.Join(c.Root, "installer", "build-config.json"), "invalid kit metadata")
	log := func(line string) {
		if strings.Contains(line, s.Password) || strings.Contains(line, s.KeyPath) {
			t.Fatal("credentials in build progress")
		}
		if line == "keytool" {
			t.Fatal("unexpected key generation")
		}
	}
	managed, err := c.Run(context.Background(), log)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(c.Root, "owner-key"), filepath.Join(filepath.Dir(managed), "sign.log")} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("unexpected managed signing artifact")
		}
	}
	for _, mutate := range []func(*Signing){
		func(bad *Signing) { bad.Alias = "another-key" },
		func(bad *Signing) { bad.Password += "!" },
	} {
		bad := s
		mutate(&bad)
		c.Signing = &bad
		if apk, err := c.Run(context.Background(), log); apk != "" || err == nil || !strings.Contains(err.Error(), "signing failed") || strings.Contains(err.Error(), s.Password) {
			t.Fatal("incorrect credentials should fail privately")
		}
	}
	if after, err := digest(s.KeyPath); err != nil || after != before {
		t.Fatal("managed signing changed the keystore")
	}
	if os.Getenv("HACKURA_SIGNING_PASSWORD") != "wrong-password" || os.Getenv("HACKURA_KEY_ALIAS") != "wrong-alias" || os.Getenv("HACKURA_KEYSTORE") != cliKey {
		t.Fatal("managed signing changed the CLI configuration")
	}
}
