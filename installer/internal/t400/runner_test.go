package t400

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/device"
)

func TestProgress(t *testing.T) {
	var seen []string
	p := progress{log: func(s string) { seen = append(seen, s) }}
	for _, chunk := range []string{"ja", "vac\r\njar\n", "d8\ndo", "ne\r\n"} {
		if _, err := p.Write([]byte(chunk)); err != nil {
			t.Fatal(err)
		}
	}
	if p.index != 4 || !slices.Equal(seen, []string{"javac", "jar", "d8"}) {
		t.Fatal("missing stages")
	}
	for _, invalid := range []string{"something private\n", "javac\n", "d8\n", "done\n"} {
		if _, err := p.Write([]byte(invalid)); err == nil {
			t.Fatal("unexpected output accepted")
		}
	}
	if len(seen) != 3 {
		t.Fatal("unexpected content logged")
	}
	var limited limitedBuffer
	if _, err := limited.Write(make([]byte, 16385)); err == nil {
		t.Fatal("oversized output accepted")
	}
}

func TestProcessIsolation(t *testing.T) {
	for _, key := range []string{"HACKURA_SIGNING_PASSWORD", "RDX_DIAGNOSTIC_SIGNING_PASSWORD", "HACKURA_KEYSTORE", "HACKURA_KEY_ALIAS", "PSModulePath", "JAVA_TOOL_OPTIONS", "ANDROID_SERIAL", "GITHUB_TOKEN"} {
		t.Setenv(key, "test-marker")
	}
	if strings.Contains(strings.Join(environment(), "\n"), "test-marker") {
		t.Fatal("private environment leaked")
	}
	if err := Compile(context.Background(), "pwsh", t.TempDir(), nil, nil); err == nil {
		t.Fatal("relative executable accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := Compile(ctx, exe, t.TempDir(), nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
}

func TestProfileComparison(t *testing.T) {
	path, err := exec.LookPath("pwsh")
	if err != nil {
		if os.Getenv("HACKURA_TEST_POWERSHELL") == "1" {
			t.Fatal(err)
		}
		t.Skip("PowerShell 7 not installed")
	}
	temp := filepath.Join(t.TempDir(), "space & apostrophe's")
	if err := os.Mkdir(temp, 0700); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, temp)
	}
	car := device.Status{Serial: "do-not-include", Compatible: true, Profile: device.Profile{
		Properties: map[string]string{
			"ro.product.brand": "Acura", "ro.product.manufacturer": "DENSO", "ro.product.device": "gen1CBD_HS",
			"ro.build.version.release": "5.1.1", "ro.build.version.sdk": "22", "ro.build.id": "LMY48P",
			"ro.build.version.incremental": "14", "ro.sf.lcd_density": "160",
		},
		Screen:   "Physical size: 1920x720",
		Packages: map[string]bool{"com.honda.settings": true, "com.honda.androidauto.projection.sink": true},
	}}
	result, err := Compare(context.Background(), path, car)
	if err != nil || !result.Match || len(result.Items) != 11 || result.Mismatches != 0 {
		t.Fatalf("unexpected match %v, %v", result, err)
	}
	b, _ := json.Marshal(result)
	if strings.Contains(string(b), car.Serial) {
		t.Fatal("serial in comparison")
	}
	if _, err = parse(append(b, '1'), car); err == nil {
		t.Fatal("trailing data accepted")
	}
	result.Items[1] = result.Items[0]
	bad, _ := json.Marshal(result)
	if _, err = parse(bad, car); err == nil {
		t.Fatal("duplicate items accepted")
	}
	car.Compatible = false
	car.Issues = []string{"brand", "display", "missing package"}
	if _, err = parse(b, car); err == nil {
		t.Fatal("contradictory result accepted")
	}
	car.Profile.Properties["ro.product.brand"] = "acura"
	car.Profile.Screen += " / Override size: 1920x720"
	car.Profile.Packages["com.honda.settings"] = false
	result, err = Compare(context.Background(), path, car)
	if err != nil || result.Match || result.Mismatches != 3 {
		t.Fatalf("mismatch: %+v, %v", result, err)
	}
	if dirs, _ := filepath.Glob(filepath.Join(temp, "hackura-t400-*")); len(dirs) != 0 {
		t.Fatal("script staging cleanup failed")
	}
}
