package build

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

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
