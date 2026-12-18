package build

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/subprocess"
	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/t400"
)

// Keep the signing passwords out of argv and unrelated build tools.
func command(ctx context.Context, passwordEnv, exe string, args ...string) *exec.Cmd {
	cmd := subprocess.CommandContext(ctx, exe, args...)
	cmd.Env = []string{}
	for _, s := range os.Environ() {
		k, _, _ := strings.Cut(s, "=")
		if strings.EqualFold(k, "HACKURA_KEYSTORE") || strings.EqualFold(k, "HACKURA_KEY_ALIAS") {
			continue // Only the CLI's project configuration reads these.
		}
		if (strings.EqualFold(k, "RDX_DIAGNOSTIC_SIGNING_PASSWORD") || strings.EqualFold(k, "HACKURA_SIGNING_PASSWORD")) && !strings.EqualFold(k, passwordEnv) {
			continue
		}
		cmd.Env = append(cmd.Env, s)
	}
	return cmd
}

type run struct {
	*project
	dir string
	log func(string)
}

// CompileSource checks the receiver Java, DEX and Android resources in a
// disposable directory. It cannot package, sign, or return an APK.
func CompileSource(ctx context.Context, root, javaHome, sdk string, log func(string)) error {
	return Config{Root: root, JavaHome: javaHome, SDK: sdk}.compileSource(ctx, log)
}

// CompileSourceHybrid runs the same disposable check using the embedded
// T400 compiler. A missing or failed PowerShell run must never be retried
// silently with a different build driver.
func CompileSourceHybrid(ctx context.Context, root, javaHome, sdk, pwsh string, log func(string)) error {
	if pwsh == "" {
		return errors.New("set up PowerShell 7 before checking the receiver source")
	}
	return Config{Root: root, JavaHome: javaHome, SDK: sdk, PowerShell: pwsh}.compileSource(ctx, log)
}

func (c Config) compileSource(ctx context.Context, log func(string)) (err error) {
	p, err := c.prepareInputs(ctx, true)
	if err != nil {
		return err
	}
	if log == nil {
		log = func(string) {}
	}
	dir, err := os.MkdirTemp("", "hackura-source-*")
	if err != nil {
		return err
	}
	defer func() {
		if cleanup := os.RemoveAll(dir); cleanup != nil {
			err = errors.Join(err, cleanup)
		}
	}()
	r := run{p, dir, log}
	if err := r.compileDex(ctx); err != nil {
		return err
	}
	// aapt validates the manifest and resource references and generates
	// Java resource IDs. No -F output archive or runtime inputs are used.
	if err := r.step(ctx, "aapt", executable(p.tools, "aapt"), "package", "-M", p.manifest,
		"-I", p.platform, "-S", filepath.Join(p.source, "usb-helper", "res"), "-m", "-J", "."); err != nil {
		return err
	}
	for _, name := range []string{"dex/classes.dex", strings.ReplaceAll(p.name, ".", "/") + "/R.java"} {
		if info, err := os.Lstat(filepath.Join(dir, name)); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return errors.New("receiver compilation did not produce DEX and resource identifiers")
		}
	}
	return ctx.Err()
}

// Run returns the absolute APK path only after all verification steps pass.
// A unique directory per run prevents a failed build from reusing a stale APK.
func (c Config) Run(ctx context.Context, log func(string)) (string, error) {
	p, err := c.prepare(ctx)
	if err != nil {
		return "", err
	}
	if log == nil {
		log = func(string) {}
	}
	hashes, err := p.inputs()
	if err != nil {
		return "", err
	}
	base := filepath.Join(p.root, "build")
	if err = os.MkdirAll(base, 0700); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(base, time.Now().UTC().Format("20060102-150405-"))
	if err != nil {
		return "", err
	}
	r := run{p, dir, log}
	if err = r.compile(ctx); err != nil {
		return "", err
	}
	if p.createKey {
		if err = r.generateKey(ctx); err != nil {
			return "", err
		}
	}
	if err = r.signAndVerify(ctx); err != nil {
		return "", err
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	if err = r.report(hashes); err != nil {
		return "", err
	}
	return filepath.Join(dir, p.artifact), nil
}

func (r run) step(ctx context.Context, name string, exe string, args ...string) error {
	r.log(name)
	if err := ctx.Err(); err != nil {
		return err
	}
	env := ""
	if name == "keytool" || name == "sign" {
		env = r.passwordEnv
	}
	cmd := command(ctx, env, exe, args...)
	cmd.Dir = r.dir
	if r.sourceOnly {
		// Temporary outputs will be deleted. Don't link to a deleted log
		// or relay compiler output containing project source to the UI.
		err := cmd.Run()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return fmt.Errorf("%s failed during the receiver source check. Check the project files and Android tools", name)
		}
		return nil
	}
	if name == "sign" && r.signing != nil {
		// apksigner reads a single line. Never put this secret in argv,
		// the environment, or a log file, even if the tool echoes it.
		cmd.Stdin = strings.NewReader(r.signing.Password + "\n")
		err := cmd.Run()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return errors.New("signing failed, check the signing key, alias and password")
		}
		return nil
	}
	file := filepath.Join(r.dir, name+".log")
	f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	cmd.Stdout, cmd.Stderr = f, f
	err = cmd.Run()
	closeErr := f.Close()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("%s failed (%w), see %s", name, err, file)
	}
	return closeErr
}

func (r run) compileDex(ctx context.Context) error {
	for _, d := range []string{"classes", "dex"} {
		if err := os.Mkdir(filepath.Join(r.dir, d), 0700); err != nil {
			return err
		}
	}
	if r.pwsh != "" {
		// Only compiler inputs cross the script boundary. Keep signing
		// configuration, APK assembly, resources and verification in Go.
		return t400.Compile(ctx, r.pwsh, r.dir, map[string]any{
			"javac": executable(r.java, "javac"), "jar": executable(r.java, "jar"),
			"java": executable(r.java, "java"), "d8": filepath.Join(r.tools, "lib", "d8.jar"),
			"platform": r.platform, "sources": r.sources, "sourceOnly": r.sourceOnly,
		}, r.log)
	}
	compile := []string{"-encoding", "UTF-8", "-source", "7", "-target", "7", "-bootclasspath", r.platform, "-d", "classes"}
	if r.sourceOnly {
		compile = append(compile, "-proc:none")
	}
	if err := r.step(ctx, "javac", executable(r.java, "javac"), append(compile, r.sources...)...); err != nil {
		return err
	}
	if err := r.step(ctx, "jar", executable(r.java, "jar"), "cf", "classes.jar", "-C", "classes", "."); err != nil {
		return err
	}
	return r.step(ctx, "d8", executable(r.java, "java"), "-cp", filepath.Join(r.tools, "lib", "d8.jar"),
		"com.android.tools.r8.D8", "--min-api", "21", "--lib", r.platform, "--output", "dex", "classes.jar")
}

func (r run) compile(ctx context.Context) error {
	if err := r.compileDex(ctx); err != nil {
		return err
	}
	pack := []string{"package", "-f", "-M", r.manifest, "-I", r.platform, "-F", "unsigned.apk"}
	update := []string{"uf", "unsigned.apk", "-C", "dex", "classes.dex"}
	if !r.diagnostic {
		pack = append(pack, "-S", filepath.Join(r.source, "usb-helper", "res"), "-A", filepath.Join(r.source, "assets"))
		// Only package the prepared *.so files, under Android's lib/<abi>/ layout.
		for _, src := range r.libraries {
			dest := filepath.Join(r.dir, "lib", filepath.Base(filepath.Dir(src)), filepath.Base(src))
			if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
				return err
			}
			if err := copyNew(src, dest); err != nil {
				return err
			}
		}
		update = append(update, "lib")
	}
	if err := r.step(ctx, "aapt", executable(r.tools, "aapt"), pack...); err != nil {
		return err
	}
	if err := r.step(ctx, "package", executable(r.java, "jar"), update...); err != nil {
		return err
	}
	return r.step(ctx, "zipalign", executable(r.tools, "zipalign"), "-f", "4", "unsigned.apk", "aligned.apk")
}

func copyNew(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

func (r run) generateKey(ctx context.Context) error {
	parent := filepath.Dir(r.key)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	temp, err := os.MkdirTemp(parent, ".new-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	key := filepath.Join(temp, "new.p12")
	if err = r.step(ctx, "keytool", executable(r.java, "keytool"), "-genkeypair", "-alias", r.alias,
		"-keyalg", "RSA", "-keysize", "2048", "-validity", "3650", "-storetype", "PKCS12", "-keystore", key,
		"-storepass:env", r.passwordEnv, "-keypass:env", r.passwordEnv, "-dname", "CN="+r.alias); err != nil {
		return err
	}
	// Create exclusively. Another simultaneous build may have generated the first key.
	if err = copyNew(key, r.key); err != nil {
		return fmt.Errorf("save new signing key: %w", err)
	}
	return nil
}

func (r run) signAndVerify(ctx context.Context) error {
	java, signer := executable(r.java, "java"), filepath.Join(r.tools, "lib", "apksigner.jar")
	passwordSource := "env:" + r.passwordEnv
	if r.signing != nil {
		passwordSource = "stdin"
	}
	if err := r.step(ctx, "sign", java, "-jar", signer, "sign", "--ks", r.key, "--ks-key-alias", r.alias,
		"--ks-pass", passwordSource, "--min-sdk-version", "21", "--v1-signing-enabled", "true",
		"--v2-signing-enabled", "true", "--v3-signing-enabled", "false", "--out", r.artifact, "aligned.apk"); err != nil {
		return err
	}
	verify := []string{"-jar", signer, "verify", "--verbose", "--print-certs"}
	if r.diagnostic {
		verify = append(verify, "--min-sdk-version", "21")
	} else {
		verify = append(verify, "--min-sdk-version", "22", "--max-sdk-version", "22")
	}
	if err := r.step(ctx, "signature", java, append(verify, r.artifact)...); err != nil {
		return err
	}
	if err := r.step(ctx, "alignment", executable(r.tools, "zipalign"), "-c", "4", r.artifact); err != nil {
		return err
	}
	return r.step(ctx, "permissions", executable(r.tools, "aapt"), "dump", "permissions", r.artifact)
}
