// Package device implements USB device checks and standard Android package
// operations. The caller verifies the signed APK and obtains confirmation.
package device

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/subprocess"
)

const (
	HackuraPackage    = "com.rdx.fullscreen.usbhelper"
	DiagnosticPackage = "org.rdxresearch.diagnostics"
	settingsPackage   = "com.honda.settings"
	projectionPackage = "com.honda.androidauto.projection.sink"
)

type Client struct {
	ADB string // Absolute path to the selected platform-tools executable.
}

// Profile is the complete allowlist passed to the T400 comparison script.
// It contains no serial, model, complete package list or private app state.
type Profile struct {
	Properties map[string]string `json:"properties"`
	Screen     string            `json:"screen"`
	Packages   map[string]bool   `json:"packages"`
}

type Status struct {
	Profile    Profile  `json:"-"`
	Serial     string   `json:"-"`
	Model      string   `json:"model"`
	API        int      `json:"api"`
	Compatible bool     `json:"compatible"`
	Issues     []string `json:"issues"`
	Hackura    bool     `json:"hackura"`
	Diagnostic bool     `json:"diagnostic"`
}

// The T400b reference profile is a hardware and software match, not a
// model-year heuristic. Keep checks ordered so reports are reproducible.
var properties = [][2]string{
	{"ro.product.brand", "Acura"},
	{"ro.product.manufacturer", "DENSO"},
	{"ro.product.device", "gen1CBD_HS"},
	{"ro.build.version.release", "5.1.1"},
	{"ro.build.version.sdk", "22"},
	{"ro.build.id", "LMY48P"},
	{"ro.build.version.incremental", "14"},
	{"ro.sf.lcd_density", "160"},
}

func (c Client) Inspect(ctx context.Context) (Status, error) {
	return c.commands(ctx).inspect()
}

func (c Client) Install(ctx context.Context, expected Status, pkg, apk string) error {
	if !filepath.IsAbs(apk) {
		return errors.New("select an APK by its absolute path")
	}
	info, err := os.Stat(apk)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return errors.New("the selected APK is missing or empty")
	}
	return c.commands(ctx).change(expected, pkg, apk)
}

func (c Client) Uninstall(ctx context.Context, expected Status, pkg string) error {
	return c.commands(ctx).change(expected, pkg, "")
}

// Use separate argv entries throughout. Use only fixed commands and strictly
// validated app arguments in the Android shell. ADB output may contain identifiers, so never relay it.
type command func(args ...string) (string, error)

func (c Client) commands(ctx context.Context) command {
	return func(args ...string) (string, error) {
		if !filepath.IsAbs(c.ADB) {
			return "", errors.New("configure an absolute path to ADB in Android platform-tools")
		}
		timeout := 15 * time.Second
		if len(args) > 2 && (args[2] == "install" || args[2] == "uninstall") {
			timeout = 2 * time.Minute
		}
		call, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		cmd := subprocess.CommandContext(call, c.ADB, args...)
		// ADB may start a server that lives longer than this process.
		cmd.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
			key, _, _ := strings.Cut(entry, "=")
			return strings.HasSuffix(strings.ToUpper(key), "_SIGNING_PASSWORD")
		})
		out, err := cmd.Output()
		if err != nil {
			if call.Err() != nil {
				return "", call.Err()
			}
			return "", errors.New("ADB failed. Check platform-tools, the USB connection and authorization")
		}
		return strings.TrimSpace(string(out)), nil
	}
}

func selectDevice(out string) (string, error) {
	header, entries, _ := strings.Cut(out, "\n")
	if strings.TrimSpace(header) != "List of devices attached" {
		return "", errors.New("unexpected ADB device list. Check Android platform-tools")
	}
	var row []string
	for _, line := range strings.Split(entries, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if row != nil {
			return "", errors.New("connect only the head unit and close any Android emulators")
		}
		row = fields
	}
	if row == nil {
		return "", errors.New("no device found. Check ADB mode and the USB data cable")
	}
	if len(row) < 2 {
		return "", errors.New("incomplete ADB device status")
	}
	switch row[1] {
	case "unauthorized":
		return "", errors.New("authorize this computer on the head unit and check again")
	case "offline":
		return "", errors.New("the device is offline. Reconnect the USB data cable")
	case "no":
		return "", errors.New("USB permission denied. Check Android USB access for this user")
	case "device":
		if len(row) == 2 && !strings.HasPrefix(row[0], "-") {
			return row[0], nil
		}
	}
	return "", errors.New("the connected device is not ready for ADB")
}

// Sanitize labels before returning them to a terminal or browser.
func safeLabel(value string, identifiers ...string) bool {
	if strings.TrimSpace(value) == "" || len(value) > 80 || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return false
	}
	value = strings.ToLower(value)
	for _, id := range identifiers {
		if strings.Contains(value, strings.ToLower(id)) {
			return false
		}
	}
	return true
}

func observation(value, serial string) string {
	if !safeLabel(value, serial) || strings.IndexFunc(value, func(c rune) bool { return unicode.Is(unicode.Cf, c) }) >= 0 {
		return "(unavailable)"
	}
	return value
}

func (run command) inspect() (Status, error) {
	out, err := run("devices")
	if err != nil {
		return Status{}, err
	}
	id, err := selectDevice(out)
	if err != nil {
		return Status{}, err
	}
	s := Status{Serial: id, Issues: []string{}, Profile: Profile{Properties: make(map[string]string), Packages: make(map[string]bool)}}
	// Query only the profile fields. An unfiltered getprop can include
	// subscriber identifiers and phone numbers.
	for _, p := range properties {
		got, err := run("-s", id, "shell", "getprop", p[0])
		if err != nil {
			return Status{}, fmt.Errorf("reading %s: %w", p[0], err)
		}
		s.Profile.Properties[p[0]] = observation(got, id)
		if got != p[1] {
			s.Issues = append(s.Issues, fmt.Sprintf("%s must be %s", p[0], p[1]))
		}
		if p[0] == "ro.build.version.sdk" {
			s.API, _ = strconv.Atoi(s.Profile.Properties[p[0]])
		}
	}
	model, err := run("-s", id, "shell", "getprop", "ro.product.model")
	if err != nil {
		return Status{}, err
	}
	if !safeLabel(model, id) {
		model = "Unknown"
	}
	s.Model = model
	size, err := run("-s", id, "shell", "wm", "size")
	if err != nil {
		return Status{}, err
	}
	s.Profile.Screen = observation(strings.ReplaceAll(strings.ReplaceAll(size, "\r", ""), "\n", " / "), id)
	if size != "Physical size: 1920x720" {
		s.Issues = append(s.Issues, "Expected a 1920x720 physical display with no size override")
	}
	pkgs, err := run.packages(id)
	if err != nil {
		return Status{}, err
	}
	for _, name := range []string{settingsPackage, projectionPackage} {
		s.Profile.Packages[name] = pkgs[name]
		if !pkgs[name] {
			s.Issues = append(s.Issues, "Missing "+name)
		}
	}
	s.Hackura = pkgs[HackuraPackage]
	s.Diagnostic = pkgs[DiagnosticPackage]
	s.Compatible = len(s.Issues) == 0
	return s, nil
}

func (run command) packages(id string) (map[string]bool, error) {
	out, err := run("-s", id, "shell", "pm", "list", "packages")
	if err != nil {
		return nil, err
	}
	found := make(map[string]bool)
	for _, line := range strings.Split(out, "\n") {
		name, ok := strings.CutPrefix(strings.TrimSpace(line), "package:")
		if !ok || name == "" || strings.ContainsAny(name, " \t") {
			return nil, errors.New("could not read the installed package list")
		}
		switch name {
		case settingsPackage, projectionPackage, HackuraPackage, DiagnosticPackage:
			found[name] = true
		}
	}
	return found, nil
}

func (s Status) installed(pkg string) bool {
	if pkg == HackuraPackage {
		return s.Hackura
	}
	return s.Diagnostic
}

// An empty apk means removal. Recheck the same device and operation after
// confirmation so an unplug or external package change cannot silently turn
// a first install into an update or target another connected head unit.
func (run command) change(expected Status, pkg, apk string) error {
	if pkg != HackuraPackage && pkg != DiagnosticPackage {
		return errors.New("unsupported package")
	}
	if !expected.Compatible || expected.Serial == "" {
		return errors.New("check compatibility before changing an app")
	}
	current, err := run.inspect()
	if err != nil {
		return err
	}
	if current.Serial != expected.Serial || !current.Compatible || current.installed(pkg) != expected.installed(pkg) {
		return errors.New("the head unit, compatibility or app status changed. Check again")
	}
	args := []string{"-s", current.Serial}
	if apk != "" {
		args = append(args, "install", "-r", apk)
	} else {
		if !current.installed(pkg) {
			return errors.New("the selected app is not installed")
		}
		args = append(args, "uninstall", pkg)
	}
	reply, err := run(args...)
	if err != nil {
		return fmt.Errorf("package change unconfirmed. Recheck device status: %w", err)
	}
	if reply[strings.LastIndexByte(reply, '\n')+1:] != "Success" {
		return errors.New("Android did not confirm the package change. Check device status and signing identity")
	}
	pkgs, err := run.packages(current.Serial)
	if err != nil || !pkgs[settingsPackage] || !pkgs[projectionPackage] || pkgs[pkg] != (apk != "") {
		return errors.New("changed package state could not be verified. Check the device again")
	}
	return nil
}
