package device

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

const (
	testSerial    = "FAKE-SERIAL"
	factory       = "package:com.honda.settings\r\r\npackage:com.honda.androidauto.projection.sink"
	packagesQuery = "shell pm list packages"
)

func TestDeviceSelection(t *testing.T) {
	for _, row := range []string{"", "unauthorized", "offline", "no permissions (USB)", "recovery", "device\nOTHER\tdevice", "device\nOTHER\toffline"} {
		list := "List of devices attached\r\n"
		if row != "" {
			list += testSerial + "\t" + row
		}
		if _, err := selectDevice(list); err == nil || strings.Contains(err.Error(), testSerial) {
			t.Errorf("%q should be rejected without a serial, got %v", row, err)
		}
	}
}

// Each fixture response is per command. All commands except enumeration
// must specify the one authorized serial, even verification after a write.
func reference() map[string]string {
	return map[string]string{
		"shell getprop ro.product.model":             "Test model",
		"shell getprop ro.product.brand":             "Acura",
		"shell getprop ro.product.manufacturer":      "DENSO",
		"shell getprop ro.product.device":            "gen1CBD_HS",
		"shell getprop ro.build.version.release":     "5.1.1",
		"shell getprop ro.build.version.sdk":         "22",
		"shell getprop ro.build.id":                  "LMY48P",
		"shell getprop ro.build.version.incremental": "14",
		"shell getprop ro.sf.lcd_density":            "160",
		"shell wm size":                              "Physical size: 1920x720",
		packagesQuery:                                factory,
	}
}

func fake(t *testing.T, outputs map[string]string) command {
	t.Helper()
	return func(args ...string) (string, error) {
		if len(args) == 1 && args[0] == "devices" {
			return "List of devices attached\r\n" + testSerial + "\tdevice\r\n", nil
		}
		if len(args) < 3 || args[0] != "-s" || args[1] != testSerial {
			t.Fatalf("command not pinned to the target: %q", args)
		}
		key := strings.Join(args[2:], " ")
		value, ok := outputs[key]
		if !ok {
			t.Fatalf("unexpected device command %q", args)
		}
		return value, nil
	}
}

func TestInspect(t *testing.T) {
	data := reference()
	data[packagesQuery] += "\npackage:" + DiagnosticPackage + "\npackage:" + HackuraPackage + ".extra"
	s, err := fake(t, data).inspect()
	if err != nil || s.Serial != testSerial || !s.Compatible || s.API != 22 || !s.Diagnostic || s.Hackura {
		t.Fatalf("reference profile: %+v, %v", s, err)
	}
	for key := range data {
		if key == "shell getprop ro.product.model" {
			continue
		}
		bad := reference()
		bad[key] = testSerial
		switch key {
		case packagesQuery:
			bad[key] = "package:com.honda.settings\npackage:com.honda.androidauto.projection.sink.extra"
		case "shell wm size":
			bad[key] = data[key] + "\nOverride size: 1920x720"
		}
		bad["shell getprop ro.product.model"] = "Model " + testSerial
		s, err := fake(t, bad).inspect()
		if err != nil || s.Compatible || len(s.Issues) != 1 {
			t.Errorf("should reject %s: %+v %v", key, s, err)
		}
		report, err := json.Marshal(s)
		if err != nil || strings.Contains(string(report), testSerial) {
			t.Errorf("unredacted status: %s", report)
		}
	}
}

func TestRefuseChangedTarget(t *testing.T) {
	// No package operation is registered, so any attempted write fails the test.
	for _, expected := range []Status{
		{Serial: "OTHER", Compatible: true},
		{Serial: testSerial, Compatible: false},
		{Serial: testSerial, Compatible: true, Hackura: true},
	} {
		if fake(t, reference()).change(expected, HackuraPackage, "test.apk") == nil {
			t.Error("accepted stale confirmation")
		}
	}
	expected := Status{Serial: testSerial, Compatible: true}
	data := reference()
	data["shell getprop ro.build.version.sdk"] = "23"
	if fake(t, data).change(expected, HackuraPackage, "test.apk") == nil {
		t.Error("accepted changed compatibility")
	}
	if fake(t, reference()).change(expected, "com.honda.settings", "") == nil {
		t.Error("accepted factory package")
	}
	if fake(t, reference()).change(expected, DiagnosticPackage, "") == nil {
		t.Error("accepted missing app")
	}
}

func TestPackageChange(t *testing.T) {
	const apk = "private folder/test.apk"
	for _, tc := range []struct {
		name, pkg, reply           string
		initial, remove, after, ok bool
	}{
		{"install", HackuraPackage, "Performing Streamed Install\r\nSuccess", false, false, true, true},
		{"update", DiagnosticPackage, "Success", true, false, true, true},
		{"remove", HackuraPackage, "Success", true, true, false, true},
		{"android refusal", DiagnosticPackage, "Failure [" + testSerial + "]", true, false, true, false},
		{"failed verification", HackuraPackage, "Success", false, false, false, false},
		{"still installed", DiagnosticPackage, "Success", true, true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := reference()
			if tc.initial {
				data[packagesQuery] += "\npackage:" + tc.pkg
			}
			path := apk
			op := "install -r " + apk
			if tc.remove {
				op = "uninstall " + tc.pkg
				path = ""
			}
			data[op] = tc.reply
			read := fake(t, data)
			expected, err := read.inspect()
			if err != nil {
				t.Fatal(err)
			}
			writes := 0
			run := command(func(args ...string) (string, error) {
				out, err := read(args...)
				if len(args) > 2 && args[2] != "shell" {
					if args[2] == "install" && (len(args) != 5 || args[4] != apk) {
						t.Fatalf("APK path should be one argument: %q", args)
					}
					writes++
					data[packagesQuery] = factory
					if tc.after {
						data[packagesQuery] += "\npackage:" + tc.pkg
					}
				}
				return out, err
			})
			err = run.change(expected, tc.pkg, path)
			if writes != 1 || (err == nil) != tc.ok || err != nil && strings.Contains(err.Error(), testSerial) {
				t.Fatalf("writes=%d, err=%v", writes, err)
			}
		})
	}
}

func TestInvalidPaths(t *testing.T) {
	ctx := context.Background()
	c := Client{ADB: "relative/adb"}
	if _, err := c.Inspect(ctx); err == nil {
		t.Fatal("accepted relative ADB path")
	}
	if err := c.Install(ctx, Status{}, HackuraPackage, ""); err == nil {
		t.Fatal("accepted empty APK path")
	}
}

func TestRedactedT400Observation(t *testing.T) {
	data := reference()
	data["shell getprop ro.product.brand"] = "secret " + testSerial
	data["shell getprop ro.build.id"] = "ABC\u202edef"
	data["shell wm size"] += "\r\nOverride size: 1920x720"
	data[packagesQuery] += "\npackage:unrelated.app"
	s, err := fake(t, data).inspect()
	if err != nil || s.Compatible {
		t.Fatalf("unexpected result: %v", err)
	}
	b, err := json.Marshal(s.Profile)
	if err != nil || strings.Contains(string(b), testSerial) || strings.Contains(string(b), "ABC") || strings.Contains(string(b), "unrelated") {
		t.Fatalf("profile leak: %s", b)
	}
	if len(s.Profile.Properties) != 8 || len(s.Profile.Packages) != 2 || s.Profile.Screen != "Physical size: 1920x720 / Override size: 1920x720" {
		t.Fatalf("unexpected profile: %+v", s.Profile)
	}
}
