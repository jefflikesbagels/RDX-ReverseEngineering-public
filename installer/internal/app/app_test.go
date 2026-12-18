package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/artifact"
	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/build"
	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/toolchain"
)

func TestManagedSigningRequiresExplicitSourceBuild(t *testing.T) {
	engine := &Engine{}
	ctx := context.Background()
	for _, q := range []Request{
		{Action: "build"},
		{Action: "build", Target: "diagnostic"},
		{Action: "build", Target: "hackura", APK: "prebuilt.apk"},
		{Action: "auto", Target: "hackura"},
		{Action: "install", Target: "hackura"},
		{Action: "confirm", Target: "hackura", Ticket: "pending"},
	} {
		engine.pending = &plan{ticket: "pending", expires: time.Now().Add(time.Minute),
			apply: func(context.Context, func(string)) (Result, error) {
				t.Fatal("managed signing applied an unrelated change")
				return Result{}, nil
			}}
		_, err := engine.RunWithSigning(ctx, q, build.Signing{}, nil)
		if err == nil || !strings.Contains(err.Error(), "explicit Hackura build") || engine.pending != nil {
			t.Fatalf("unexpected managed signing outcome for %+v: %v", q, err)
		}
	}
}

// POSIX shell fixture with no dependencies outside shell builtins. Record
// every write separately from the device state Android later reports.
const fakeADB = `
set -eu
test -z "${HACKURA_SIGNING_PASSWORD-}" && test -z "${RDX_DIAGNOSTIC_SIGNING_PASSWORD-}" || exit 12
cd "$FIXTURE"
if [ "$1" = devices ]; then
	printf 'List of devices attached\r\n%s\tdevice\r\n' "$FIXTURE_SERIAL"
	exit 0
fi
test "$1" = -s && test "$2" = "$FIXTURE_SERIAL" || exit 13
shift 2
case "$*" in
"shell getprop ro.product.brand") echo Acura ;;
"shell getprop ro.product.manufacturer") echo DENSO ;;
"shell getprop ro.product.device") echo gen1CBD_HS ;;
"shell getprop ro.product.model") echo TestUnit ;;
"shell getprop ro.build.version.release") echo 5.1.1 ;;
"shell getprop ro.build.version.sdk") echo "$FIXTURE_API" ;;
"shell getprop ro.build.id") echo LMY48P ;;
"shell getprop ro.build.version.incremental") echo 14 ;;
"shell getprop ro.sf.lcd_density") echo 160 ;;
"shell wm size") echo 'Physical size: 1920x720' ;;
"shell pm list packages")
	echo package:com.honda.settings
	echo package:com.honda.androidauto.projection.sink
	if test -s installed; then echo package:org.rdxresearch.diagnostics; fi ;;
"install -r "*)
	echo install >> writes
	test "$#" -eq 3 && test -s "$3" && test "$3" != "$FIXTURE/downloads/headunit-diagnostics-0.1.0.apk" || exit 14
	echo "$3" > snapshot
	case "$FIXTURE_REPLY" in
	noack) echo "Failure [$FIXTURE_SERIAL]"; exit 0 ;;
	unchanged) echo Success; exit 0 ;;
	esac
	echo installed > installed
	echo Success ;;
"uninstall org.rdxresearch.diagnostics")
	echo uninstall >> writes
	: > installed
	echo Success ;;
*) echo unexpected >> writes; exit 15 ;;
esac
`

type fixture struct {
	t      *testing.T
	root   string
	engine Engine
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX fake ADB")
	}
	sh, err := exec.LookPath("sh")
	if err != nil || !filepath.IsAbs(sh) {
		t.Skip("requires a shell for fake ADB")
	}
	f := &fixture{t: t, root: filepath.Join(t.TempDir(), "project with spaces")}
	sdk := filepath.Join(f.root, "SDK")
	bin := filepath.Join(sdk, "platform-tools", "adb")
	for _, file := range []string{"platforms/android-33/android.jar", "build-tools/32.0.0/aapt", "build-tools/32.0.0/zipalign", "build-tools/32.0.0/lib/d8.jar", "build-tools/32.0.0/lib/apksigner.jar"} {
		f.write(filepath.Join(sdk, file), nil)
	}
	f.write(bin, []byte("#!"+sh+"\n"+fakeADB))
	f.write(filepath.Join(f.root, "writes"), nil)
	t.Setenv("HOME", f.root)
	t.Setenv("ANDROID_HOME", sdk)
	t.Setenv("ANDROID_SDK_ROOT", sdk)
	t.Setenv("PATH", filepath.Dir(bin))
	t.Setenv("FIXTURE", f.root)
	t.Setenv("FIXTURE_SERIAL", "TEST-PRIVATE-ADB")
	t.Setenv("FIXTURE_API", "22")
	t.Setenv("FIXTURE_REPLY", "success")
	t.Setenv("HACKURA_SIGNING_PASSWORD", "test-only")
	t.Setenv("RDX_DIAGNOSTIC_SIGNING_PASSWORD", "test-only")
	if toolchain.Discover(f.root).ADB != bin {
		t.Fatal("refusing to run without fake ADB")
	}
	return f
}

func (f *fixture) write(path string, b []byte) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0700); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) withDiagnostic() string {
	f.t.Helper()
	src := artifact.DefaultPath(filepath.Join("..", "..", ".."), true)
	b, err := os.ReadFile(src)
	if errors.Is(err, os.ErrNotExist) {
		f.t.Skip("public diagnostic omitted from this source tree")
	}
	if err != nil {
		f.t.Fatal(err)
	}
	dest := artifact.DefaultPath(f.root, true)
	f.write(dest, b)
	return dest
}

func (f *fixture) run(action, ticket string) (Result, error) {
	f.t.Helper()
	r, err := f.engine.Run(context.Background(), Request{Action: action, Target: "diagnostic", Root: f.root, Ticket: ticket}, func(line string) {
		if strings.Contains(line, "TEST-PRIVATE") {
			f.t.Fatal("ADB identifier in progress output")
		}
	})
	b, marshalErr := json.Marshal(r)
	if marshalErr != nil || strings.Contains(string(b), "TEST-PRIVATE") || (err != nil && strings.Contains(err.Error(), "TEST-PRIVATE")) {
		f.t.Fatal("could not return a redacted result")
	}
	return r, err
}

func (f *fixture) writes(want string) {
	f.t.Helper()
	b, err := os.ReadFile(filepath.Join(f.root, "writes"))
	if err != nil || string(b) != want {
		f.t.Fatalf("writes %q, want %q (%v)", b, want, err)
	}
}

func (f *fixture) plan(action string) string {
	f.t.Helper()
	r, err := f.run(action, "")
	if err != nil || r.Ticket == "" || r.Car == nil || !r.Car.Compatible {
		f.t.Fatalf("no confirmation for %s: %s %v", action, r.Summary, err)
	}
	if action == "install" && (r.APK == nil || r.APK.SHA256 != artifact.DiagnosticHash) {
		f.t.Fatal("missing pinned diagnostic")
	}
	f.writes("")
	return r.Ticket
}

func TestDiagnosticInstall(t *testing.T) {
	for _, mode := range []string{"success", "new serial", "changed file", "noack", "unchanged"} {
		t.Run(mode, func(t *testing.T) {
			f := newFixture(t)
			apk := f.withDiagnostic()
			ticket := f.plan("install")
			switch mode {
			case "new serial":
				t.Setenv("FIXTURE_SERIAL", "TEST-PRIVATE-OTHER")
			case "changed file":
				f.write(apk, []byte("replaced after review"))
			default:
				t.Setenv("FIXTURE_REPLY", mode)
			}
			_, err := f.run("confirm", ticket)
			if (err == nil) != (mode == "success") {
				t.Fatalf("unexpected result for %s: %v", mode, err)
			}
			if _, err := f.run("confirm", ticket); err == nil {
				t.Fatal("replayed confirmation")
			}
			if mode == "new serial" || mode == "changed file" {
				f.writes("")
				return
			}
			f.writes("install\n")
			path, err := os.ReadFile(filepath.Join(f.root, "snapshot"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = os.Stat(strings.TrimSpace(string(path))); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("install snapshot was not removed")
			}
		})
	}
}

func TestUninstallConfirmation(t *testing.T) {
	for _, mode := range []string{"confirm", "cancel", "expired", "wrong ticket", "other action", "changed profile"} {
		t.Run(mode, func(t *testing.T) {
			f := newFixture(t)
			f.write(filepath.Join(f.root, "installed"), []byte("present"))
			ticket := f.plan("uninstall")
			switch mode {
			case "expired":
				f.engine.pending.expires = time.Now().Add(-time.Minute)
			case "cancel", "other action":
				action := "cancel"
				if mode == "other action" {
					action = "check"
				}
				if _, err := f.run(action, ticket); err != nil {
					t.Fatal(err)
				}
			case "wrong ticket":
				if _, err := f.run("confirm", "wrong"); err == nil {
					t.Fatal("accepted wrong ticket")
				}
			case "changed profile":
				t.Setenv("FIXTURE_API", "23")
			}
			_, err := f.run("confirm", ticket)
			if (err == nil) != (mode == "confirm") {
				t.Fatalf("unexpected confirmation result: %v", err)
			}
			if _, err := f.run("confirm", ticket); err == nil {
				t.Fatal("replayed confirmation")
			}
			if mode == "confirm" {
				f.writes("uninstall\n")
			} else {
				f.writes("")
			}
		})
	}
}

func TestProfileMismatch(t *testing.T) {
	f := newFixture(t)
	t.Setenv("FIXTURE_API", "23")
	for _, action := range []string{"compat", "auto", "uninstall"} {
		r, err := f.run(action, "")
		if err == nil || r.Ticket != "" || r.Car == nil || r.Car.Compatible || len(r.Car.Issues) == 0 {
			t.Fatalf("failed to stop %s at compatibility", action)
		}
		if action == "compat" {
			data, err := os.ReadFile(r.Report)
			if err != nil || !json.Valid(data) || strings.Contains(string(data), "TEST-PRIVATE") {
				t.Fatal("invalid or identifying compatibility report")
			}
		}
	}
	f.writes("")
}

func TestADBSetupReviewOnlyCoversConnectionTools(t *testing.T) {
	f := newFixture(t)
	t.Setenv("JAVA_HOME", "")
	t.Setenv("XDG_CACHE_HOME", filepath.Join(f.root, "empty-cache"))
	// Leave only the fixture's Platform-Tools in place. Setup must not
	// request any network resources for Java or Android build tools.
	if err := os.Rename(filepath.Join(f.root, "SDK", "platforms"), filepath.Join(f.root, "hidden")); err != nil {
		t.Fatal(err)
	}
	before, err := f.run("doctor", "")
	if err != nil || before.Tools.ADB == "" || before.Tools.SDK != "" || !strings.Contains(before.Summary, "ready for Diagnostics") {
		t.Fatalf("unexpected ADB-only status: %+v %v", before, err)
	}
	review, err := f.run("setup-adb", "")
	if err != nil || review.Ticket == "" || !strings.Contains(review.Summary, "only Android Platform-Tools") || !strings.Contains(review.Summary, "SDK license") {
		t.Fatalf("unexpected ADB-only review: %+v %v", review, err)
	}
	after, err := f.run("confirm", review.Ticket)
	if err != nil || after.Tools.ADB != before.Tools.ADB || after.Tools.SDK != "" {
		t.Fatalf("unexpected result: %+v %v", after, err)
	}
	if _, err := f.run("confirm", review.Ticket); err == nil {
		t.Fatal("setup approval was reusable")
	}
	f.writes("")
}

func TestT400ReportWithSimulatedUnit(t *testing.T) {
	path, err := exec.LookPath("pwsh")
	if err != nil {
		t.Skip("requires PowerShell 7")
	}
	f := newFixture(t)
	t.Setenv("PATH", os.Getenv("PATH")+string(os.PathListSeparator)+filepath.Dir(path))
	t.Setenv("FIXTURE_API", "23")
	r, err := f.run("compat", "")
	if err == nil || r.Ticket != "" || r.Car == nil || r.Car.Compatible || r.Comparison == nil || r.Comparison.Mismatches != 1 || r.Report == "" {
		t.Fatalf("expected saved mismatch, got %+v, %v", r, err)
	}
	b, err := os.ReadFile(r.Report)
	if err != nil || !json.Valid(b) || strings.Contains(string(b), "TEST-PRIVATE") || !strings.Contains(string(b), "comparison") || !strings.Contains(string(b), "ro.build.version.sdk") {
		t.Fatalf("unexpected comparison: %s %v", b, err)
	}
	f.writes("")
}

func TestHybridSetupScope(t *testing.T) {
	f := newFixture(t)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	f.write(filepath.Join(f.root, "pwsh"), []byte("not invoked during discovery"))
	t.Setenv("PATH", os.Getenv("PATH")+string(os.PathListSeparator)+f.root)
	for _, scope := range []string{"setup-check", "setup-powershell"} {
		r, err := f.run(scope, "")
		if err != nil || r.Ticket == "" || !strings.Contains(r.Summary, "PowerShell 7") || strings.Contains(r.Summary, "JDK") || strings.Contains(r.Summary, "SDK license") != (scope == "setup-check") {
			t.Fatalf("bad scope %s: %+v %v", scope, r, err)
		}
		if _, err = f.run("cancel", r.Ticket); err != nil {
			t.Fatal(err)
		}
		if _, err = f.run("confirm", r.Ticket); err == nil {
			t.Fatal("cancelled ticket reused")
		}
		r, err = f.run(scope, "")
		if err != nil {
			t.Fatal(err)
		}
		ok, err := f.run("confirm", r.Ticket)
		if err != nil || ok.Tools == nil || ok.Tools.PowerShell == "" || ok.Tools.ADB == "" {
			t.Fatalf("unexpected setup result: %+v, %v", ok, err)
		}
	}
	f.writes("")
}
