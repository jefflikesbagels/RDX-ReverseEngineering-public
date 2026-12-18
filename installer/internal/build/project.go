// Package build compiles locally prepared Android sources. It never talks to
// a device, fetches dependencies or executes project-supplied build scripts.
package build

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// Signing identifies an existing private key for one receiver build.
// The caller owns the keystore and its lifetime.
type Signing struct {
	KeyPath, Alias, Password string `json:"-"`
}

type Config struct {
	Root, JavaHome, SDK string
	PowerShell          string // Absolute path from tool discovery. Empty selects the native compiler driver.
	Diagnostic          bool
	Signing             *Signing `json:"-"` // nil retains the CLI's environment-based signing
}

type project struct {
	root, source, manifest, name, version, label, artifact string
	java, tools, platform, pwsh                            string
	sources, libraries                                     []string
	diagnostic, sourceOnly                                 bool
	key, alias, passwordEnv                                string
	signing                                                *Signing
	createKey                                              bool
}

func executable(dir, name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(dir, name)
}

// Check tests the build prerequisites without creating a key or build directory.
func (c Config) Check() error {
	_, err := c.prepare(context.Background())
	return err
}

// Java wrappers may print options and launch warnings before the version.
var java17 = regexp.MustCompile(`(?m)^javac 17([.\s]|$)`)

func (c Config) prepare(ctx context.Context) (*project, error) {
	return c.prepareInputs(ctx, false)
}

func (c Config) prepareInputs(ctx context.Context, sourceOnly bool) (*project, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.Signing != nil && c.Diagnostic {
		return nil, errors.New("managed signing is only available for the Hackura receiver")
	}
	if c.Root == "" || c.JavaHome == "" || c.SDK == "" {
		return nil, errors.New("select a project and set JAVA_HOME and ANDROID_HOME (or ANDROID_SDK_ROOT)")
	}
	if c.PowerShell != "" && !filepath.IsAbs(c.PowerShell) {
		return nil, errors.New("use an absolute path to PowerShell 7")
	}
	for _, path := range []*string{&c.Root, &c.JavaHome, &c.SDK} {
		abs, err := filepath.Abs(*path)
		if err != nil {
			return nil, err
		}
		*path = abs
	}
	p := &project{
		root: c.Root, diagnostic: c.Diagnostic, signing: c.Signing, sourceOnly: sourceOnly,
		pwsh:     c.PowerShell,
		java:     filepath.Join(c.JavaHome, "bin"),
		tools:    filepath.Join(c.SDK, "build-tools", "32.0.0"),
		platform: filepath.Join(c.SDK, "platforms", "android-33", "android.jar"),
	}
	required := []string{
		executable(p.java, "javac"), executable(p.java, "java"), executable(p.java, "jar"),
		executable(p.tools, "aapt"), filepath.Join(p.tools, "lib", "d8.jar"), p.platform,
	}
	if p.pwsh != "" {
		required = append(required, p.pwsh)
	}
	if !sourceOnly {
		required = append(required, executable(p.java, "keytool"), executable(p.tools, "zipalign"), filepath.Join(p.tools, "lib", "apksigner.jar"))
	}
	for _, name := range required {
		info, err := os.Stat(name)
		if err != nil {
			return nil, fmt.Errorf("check Java 17 and Android SDK 33 with Build-Tools 32.0.0: %w", err)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("expected a tool file at %s", name)
		}
	}
	versionCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	version, err := command(versionCtx, "", executable(p.java, "javac"), "-version").CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("check javac -version: %w", err)
	}
	if !java17.Match(version) {
		return nil, errors.New("JAVA_HOME must point to JDK 17")
	}
	if c.Diagnostic {
		p.source = filepath.Join(c.Root, "diagnostic-app")
		p.name = "org.rdxresearch.diagnostics"
		p.manifest = filepath.Join(p.source, "AndroidManifest.xml")
		p.artifact = "headunit-diagnostics-0.1.0.apk"
		p.sources = []string{filepath.Join(p.source, "source", "org", "rdxresearch", "diagnostics", "DiagnosticActivity.java")}
		p.passwordEnv, p.alias = "RDX_DIAGNOSTIC_SIGNING_PASSWORD", "public-diagnostic"
		p.key = filepath.Join(p.source, "build", "local-signing", "public-diagnostic.p12")
	} else {
		p.source = filepath.Join(c.Root, "app-source")
		p.name = "com.rdx.fullscreen.usbhelper"
		p.manifest = filepath.Join(p.source, "usb-helper", "AndroidManifest.xml")
		p.artifact = "hackura.apk"
		if !sourceOnly && p.signing == nil {
			p.passwordEnv, p.alias = "HACKURA_SIGNING_PASSWORD", "hackura-owner"
			p.key = filepath.Join(c.Root, "owner-key", "owner-signing.p12")
			if key := os.Getenv("HACKURA_KEYSTORE"); key != "" {
				p.key, err = filepath.Abs(key)
				if err != nil {
					return nil, err
				}
			}
			if alias := os.Getenv("HACKURA_KEY_ALIAS"); alias != "" {
				p.alias = alias
			}
		}
		if err := p.ownerFiles(); err != nil {
			return nil, err
		}
	}
	if err := p.readManifest(); err != nil {
		return nil, err
	}
	if !sourceOnly {
		if err := p.checkSigning(); err != nil {
			return nil, err
		}
	}
	return p, nil
}

func (p *project) readManifest() error {
	var manifest struct {
		Package string `xml:"package,attr"`
		Version string `xml:"versionName,attr"`
		SDK     struct {
			Min    int `xml:"minSdkVersion,attr"`
			Target int `xml:"targetSdkVersion,attr"`
		} `xml:"uses-sdk"`
	}
	raw, err := os.ReadFile(p.manifest)
	if err != nil {
		return err
	}
	if err = xml.Unmarshal(raw, &manifest); err != nil {
		return err
	}
	if manifest.Package != p.name || manifest.Version == "" || (p.diagnostic && manifest.Version != "0.1.0") {
		return fmt.Errorf("unexpected package or version in %s", p.manifest)
	}
	p.version, p.label = manifest.Version, manifest.Version
	if p.diagnostic {
		if manifest.SDK.Min != 21 || manifest.SDK.Target != 22 {
			return errors.New("diagnostic manifest must target API 22 with minimum API 21")
		}
		if _, err := os.Stat(p.sources[0]); err != nil {
			return err
		}
		return nil
	}
	// Only legacy CLI builds read optional tester-kit metadata.
	if p.sourceOnly || p.signing != nil {
		return nil
	}
	cfg, err := os.ReadFile(filepath.Join(p.root, "installer", "build-config.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var meta struct{ Label string }
	if err = json.Unmarshal([]byte(strings.TrimPrefix(string(cfg), "\ufeff")), &meta); err != nil {
		return err
	}
	if meta.Label != "" {
		p.label = meta.Label
	}
	return nil
}

// Helper versions supersede shared Java files by basename, as in the tester kit.
func (p *project) ownerFiles() error {
	helper := map[string]bool{}
	trees := []string{"usb-helper/source", "src", "usb-helper/res"}
	if !p.sourceOnly {
		trees = append(trees, "assets", "libs")
	}
	for _, tree := range trees {
		base := filepath.Join(p.source, tree)
		count := 0
		err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				return nil
			}
			if path == base || !entry.Type().IsRegular() {
				return fmt.Errorf("unexpected build input %s", path)
			}
			switch tree {
			case "usb-helper/source", "src":
				if filepath.Ext(path) != ".java" {
					return nil
				}
				key := strings.ToLower(entry.Name())
				if tree == "usb-helper/source" {
					helper[key] = true
				} else if helper[key] {
					return nil
				}
				p.sources = append(p.sources, path)
			case "libs":
				if filepath.Ext(path) != ".so" || filepath.Dir(filepath.Dir(path)) != base {
					return nil
				}
				p.libraries = append(p.libraries, path)
			}
			count++
			return nil
		})
		if err != nil {
			return fmt.Errorf("check prepared app-source: %w", err)
		}
		if count == 0 && tree != "src" {
			return fmt.Errorf("no prepared inputs in %s", base)
		}
	}
	return nil
}

func (p *project) checkSigning() error {
	if s := p.signing; s != nil {
		if !filepath.IsAbs(s.KeyPath) || strings.TrimSpace(s.Alias) == "" || s.Password == "" ||
			strings.ContainsAny(s.Alias, "\x00\r\n") || strings.ContainsAny(s.Password, "\x00\r\n") {
			return errors.New("an existing signing key, alias and password are required")
		}
		info, err := os.Lstat(s.KeyPath)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return errors.New("managed signing key is missing or invalid, restore the original key")
		}
		p.key, p.alias = s.KeyPath, s.Alias
		return nil // No environment fallback or replacement key generation.
	}
	info, err := os.Lstat(p.key)
	switch {
	case err == nil:
		if !info.Mode().IsRegular() || info.Size() == 0 {
			return errors.New("invalid signing keystore, restore the original file")
		}
	case !errors.Is(err, fs.ErrNotExist):
		return err
	case !p.diagnostic && os.Getenv("HACKURA_KEYSTORE") != "":
		return fmt.Errorf("HACKURA_KEYSTORE must point to an existing file: %w", err)
	default:
		entries, err := os.ReadDir(filepath.Dir(p.key))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if len(entries) > 0 {
			return errors.New("signing directory is populated but the keystore is missing, restore the original signing identity")
		}
		p.createKey = true
	}
	password := os.Getenv(p.passwordEnv)
	if password == "" {
		return fmt.Errorf("set %s privately for local signing", p.passwordEnv)
	}
	if p.createKey && len([]rune(password)) < 6 {
		return fmt.Errorf("%s must contain at least six characters for a new keystore", p.passwordEnv)
	}
	return nil
}
