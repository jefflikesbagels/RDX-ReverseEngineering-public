// Package app is the single action and confirmation layer for the CLI and GUI.
package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/artifact"
	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/build"
	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/device"
	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/t400"
	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/toolchain"
)

const Version = "0.6.0"

type Request struct {
	Action string `json:"action"`
	Root   string `json:"root"`
	Target string `json:"target"`
	APK    string `json:"apk"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	Ticket string `json:"ticket"`
}

type Result struct {
	Comparison *t400.Comparison `json:"comparison,omitempty"`
	Summary    string           `json:"summary"`
	Root       string           `json:"root,omitempty"`
	Tools      *toolchain.Tools `json:"tools,omitempty"`
	DefaultAPK string           `json:"defaultAPK,omitempty"`
	Car        *device.Status   `json:"car,omitempty"`
	APK        *artifact.APK    `json:"apk,omitempty"`
	Phones     []device.Phone   `json:"phones,omitempty"`
	Report     string           `json:"report,omitempty"`
	Ticket     string           `json:"ticket,omitempty"`
}

type plan struct {
	ticket  string
	expires time.Time
	apply   func(context.Context, func(string)) (Result, error)
}

type Engine struct {
	// Desktop bundles never use executables discovered inside a project.
	Bundled bool
	mu      sync.Mutex
	pending *plan
}

func DefaultRoot() string {
	cwd, _ := os.Getwd()
	exe, _ := os.Executable()
	for _, p := range []string{cwd, filepath.Dir(cwd), filepath.Dir(exe), filepath.Dir(filepath.Dir(exe))} {
		for _, dir := range []string{"app-source", "diagnostic-app", "installer/app"} {
			if st, err := os.Stat(filepath.Join(p, dir)); err == nil && st.IsDir() {
				return p
			}
		}
	}
	return cwd
}

func (e *Engine) ask(r Result, message string, apply func(context.Context, func(string)) (Result, error)) (Result, error) {
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		return Result{}, err
	}
	r.Summary = message
	r.Ticket = hex.EncodeToString(b[:])
	e.pending = &plan{r.Ticket, time.Now().Add(3 * time.Minute), apply}
	return r, nil
}

func (e *Engine) Run(ctx context.Context, q Request, log func(string)) (Result, error) {
	return e.run(ctx, q, nil, log)
}

// RunWithSigning is for a single local receiver build. Credentials never
// enter a UI request, result or pending device confirmation.
func (e *Engine) RunWithSigning(ctx context.Context, q Request, signing build.Signing, log func(string)) (Result, error) {
	return e.run(ctx, q, &signing, log)
}

func (e *Engine) run(ctx context.Context, q Request, signing *build.Signing, log func(string)) (Result, error) {
	var r Result
	if log == nil {
		log = func(string) {}
	}
	if !e.mu.TryLock() {
		return r, errors.New("an operation is already running")
	}
	defer e.mu.Unlock()
	prev := e.pending
	e.pending = nil // Single use, and a new action invalidates any previous confirmation.
	if signing != nil && (q.Action != "build" || q.Target != "hackura" || q.APK != "") {
		return r, errors.New("managed signing requires an explicit Hackura build from source")
	}
	if q.Action == "confirm" || q.Action == "cancel" {
		if prev == nil || q.Ticket != prev.ticket || time.Now().After(prev.expires) {
			return r, errors.New("confirmation expired. Review the action again")
		}
		if q.Action == "cancel" {
			return Result{Summary: "Cancelled before applying changes."}, nil
		}
		return prev.apply(ctx, log)
	}
	if q.Target == "" {
		q.Target = "hackura"
	}
	if q.Target != "hackura" && q.Target != "diagnostic" {
		return r, errors.New("target must be hackura or diagnostic")
	}
	diag := q.Target == "diagnostic"
	name, pkg := "Hackura", device.HackuraPackage
	if diag {
		name, pkg = "Head Unit Diagnostics", device.DiagnosticPackage
	}
	if q.Root == "" {
		q.Root = DefaultRoot()
	}
	root, err := filepath.Abs(q.Root)
	if err != nil {
		return r, err
	}
	if st, err := os.Stat(root); err != nil || !st.IsDir() {
		return r, errors.New("select an existing local project folder")
	}
	r.Root = root
	toolRoot := root
	if signing != nil || e.Bundled {
		// Never select legacy project-bundled tools for a managed identity.
		toolRoot = ""
	}
	tools := toolchain.Discover(toolRoot)
	r.Tools = &tools
	path := q.APK
	if path == "" {
		path = artifact.DefaultPath(root, diag)
	} else if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	r.DefaultAPK = artifact.DefaultPath("", diag)
	cfg := build.Config{Root: root, JavaHome: tools.JavaHome, SDK: tools.SDK, PowerShell: tools.PowerShell, Diagnostic: diag, Signing: signing}
	switch q.Action {
	case "doctor":
		r.Summary = "Tool check complete."
		if tools.ADB == "" {
			r.Summary = "USB tools are missing. Run setup-adb for Diagnostics, setup for all tools, or enter the Nix shell."
		} else if tools.JavaHome == "" || tools.SDK == "" {
			r.Summary = "ADB is ready for Diagnostics. To verify or build a receiver, run setup or enter the Nix shell."
		} else if tools.PowerShell == "" {
			r.Summary = "Basic tools are ready. Run setup-powershell to add T400 compatibility reports and compilation."
		}
		return r, nil
	case "setup", "setup-adb", "setup-check", "setup-powershell":
		return e.prepare(r, q.Action, toolRoot)
	case "install", "auto", "uninstall", "build", "check", "compat", "verify", "logs", "devices", "rename":
	default:
		return r, fmt.Errorf("unknown action %q", q.Action)
	}
	if q.Action == "build" || q.Action == "auto" {
		if q.APK != "" {
			return r, errors.New("build and auto create a fresh APK. Use install for an existing file")
		}
		if q.Action == "auto" {
			if tools.ADB == "" {
				return r, errors.New("ADB unavailable. Run setup-adb or enter the Nix shell")
			}
			log("Checking compatibility before building")
			s, err := (device.Client{ADB: tools.ADB}).Inspect(ctx)
			if err != nil {
				return r, err
			}
			r.Car = &s
			if !s.Compatible {
				return r, errors.New("profile mismatch. Build stopped")
			}
		}
		if tools.PowerShell != "" {
			log("Running the embedded T400 Java compiler with PowerShell 7")
		} else if e.Bundled {
			return r, errors.New("PowerShell 7 is missing. Prepare the build tools before continuing")
		} else {
			log("PowerShell 7 is unavailable. Using the built-in Java compiler driver")
		}
		path, err = cfg.Run(ctx, log)
		if err != nil {
			return r, err
		}
	}
	if q.Action == "build" || q.Action == "verify" || q.Action == "install" || q.Action == "auto" {
		log("Checking the APK identity and integrity")
		a, err := artifact.Verify(ctx, tools, path, pkg)
		if err != nil {
			return r, err
		}
		r.APK = &a
		if q.Action == "build" || q.Action == "verify" {
			r.Summary = name + " verified. No device changes."
			if q.Action == "build" {
				r.Summary = name + " built and verified. No device changes."
			}
			return r, nil
		}
	}
	if tools.ADB == "" {
		return r, errors.New("ADB unavailable. Run setup-adb or enter the Nix shell")
	}
	client := device.Client{ADB: tools.ADB}
	log("Checking the connected head unit")
	car, err := client.Inspect(ctx)
	if err != nil {
		return r, err
	}
	if r.Car != nil && car.Serial != r.Car.Serial {
		return r, errors.New("head unit changed while building")
	}
	r.Car = &car
	if q.Action == "compat" {
		if tools.PowerShell != "" {
			log("Comparing the connected unit with the T400 profile in PowerShell 7")
			r.Comparison, err = t400.Compare(ctx, tools.PowerShell, car)
			if err != nil {
				car.Compatible = false
				car.Issues = append(car.Issues, "T400 comparison could not be verified")
				return r, err
			}
		} else {
			log("Saving a basic USB report. PowerShell 7 adds T400 field comparisons")
		}
		r.Report, err = report(root, car, r.Comparison)
		if err != nil {
			return r, err
		}
	}
	if !car.Compatible {
		return r, errors.New("head unit does not match the tested profile. Stop and review the differences")
	}
	if q.Action == "check" || q.Action == "compat" {
		r.Summary = "Connected. The head unit matches the tested profile."
		return r, nil
	}
	if q.Action == "devices" || q.Action == "rename" || q.Action == "logs" {
		if diag {
			return r, errors.New("phone and log actions require the Hackura target")
		}
		if !car.Hackura {
			return r, errors.New("Hackura is not installed on this head unit")
		}
		if q.Action == "logs" {
			r.Report, err = client.Logs(ctx, car, root)
			if err == nil {
				r.Summary = "Saved Hackura logs locally. Keep these files private."
			}
			return r, err
		}
		phones, err := client.Phones(ctx, car)
		if err != nil {
			return r, err
		}
		r.Phones = phones
		if q.Action == "devices" {
			r.Summary = fmt.Sprintf("Saved phones: %d", len(phones))
			return r, nil
		}
		for _, phone := range phones {
			if phone.ID == q.ID && strings.TrimSpace(q.Name) != "" {
				return e.ask(r, fmt.Sprintf("Rename %q (%s) to %q on %s?", phone.Name, q.ID, q.Name, car.Model), func(ctx context.Context, _ func(string)) (Result, error) {
					if err := client.Rename(ctx, car, phone, q.Name); err != nil {
						return Result{}, err
					}
					return Result{Summary: "Phone renamed."}, nil
				})
			}
		}
		return r, errors.New("select a listed phone ID and a nonempty name")
	}
	installed := car.Hackura
	if diag {
		installed = car.Diagnostic
	}
	if q.Action == "uninstall" {
		if !installed {
			return r, errors.New("the selected app is not installed")
		}
		warning := "This removes the app and its local data. Keep the vehicle parked."
		if !diag {
			warning += " Turn wireless projection off and restore any settings from the previous kit first. This only removes the package."
		}
		return e.ask(r, fmt.Sprintf("Remove %s from %s? %s", name, car.Model, warning), func(ctx context.Context, log func(string)) (Result, error) {
			log("Rechecking the head unit before removal")
			if err := client.Uninstall(ctx, car, pkg); err != nil {
				return Result{}, err
			}
			return Result{Summary: name + " removed. Package absence confirmed."}, nil
		})
	}
	verb := "Install"
	if installed {
		verb = "Update"
	}
	question := fmt.Sprintf("%s %s on %s? Park the vehicle and disconnect the phone. Proceed only if you trust the APK and have permission to change this head unit.", verb, name, car.Model)
	if !diag {
		question += " Android permissions and startup settings remain under your control."
	}
	apk := *r.APK
	return e.ask(r, question, func(ctx context.Context, log func(string)) (Result, error) {
		log("Rechecking the file, device and package status")
		tmp, cleanup, err := apk.Snapshot()
		if err != nil {
			return Result{}, err
		}
		defer cleanup()
		if err = client.Install(ctx, car, pkg, tmp); err != nil {
			return Result{}, err
		}
		return Result{Summary: name + " installed. Package presence confirmed. Restore the original USB mode after disconnecting."}, nil
	})
}

func report(root string, car device.Status, comparison *t400.Comparison) (string, error) {
	dir := filepath.Join(root, "build", "reports")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "compatibility-*.json")
	if err != nil {
		return "", err
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	err = enc.Encode(struct {
		device.Status
		Comparison *t400.Comparison `json:"comparison,omitempty"`
	}{car, comparison})
	closeErr := f.Close()
	if err = errors.Join(err, closeErr); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}
