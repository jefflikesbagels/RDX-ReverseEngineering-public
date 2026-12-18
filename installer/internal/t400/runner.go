// Package t400 runs reviewed fragments of the two tester kits. Scripts have no
// device access or signing responsibilities. Only these embedded entry points
// can be invoked, regardless of the selected CLI project or working directory.
package t400

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/subprocess"
)

//go:embed compat.ps1
var compatibility []byte

//go:embed compile.ps1
var compiler []byte

// Pass only OS and runtime settings needed by pwsh and the JDK. In particular
// no signing passwords, user-defined module paths or Java options are forwarded.
func environment() []string {
	env := []string{"POWERSHELL_TELEMETRY_OPTOUT=1", "POWERSHELL_UPDATECHECK=Off", "DOTNET_CLI_TELEMETRY_OPTOUT=1", "DOTNET_NOLOGO=1"}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(key) {
		case "HOME", "USER", "PATH", "TMPDIR", "TMP", "TEMP", "LANG", "LC_ALL", "LC_CTYPE", "XDG_CACHE_HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "LD_LIBRARY_PATH", "SYSTEMROOT", "WINDIR", "COMSPEC", "PATHEXT", "PROGRAMFILES", "PROGRAMFILES(X86)", "PROGRAMDATA", "USERPROFILE", "LOCALAPPDATA", "APPDATA", "HOMEDRIVE", "HOMEPATH", "PROCESSOR_ARCHITECTURE", "NUMBER_OF_PROCESSORS", "USERNAME":
			env = append(env, entry)
		}
	}
	return env
}

func invoke(ctx context.Context, pwsh, cwd string, program []byte, input any, output io.Writer) error {
	if !filepath.IsAbs(pwsh) {
		return errors.New("PowerShell 7 is missing. Prepare the tools and try again")
	}
	data, err := json.Marshal(input)
	if err != nil {
		return errors.New("could not prepare T400 input")
	}
	dir, err := os.MkdirTemp("", "hackura-t400-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "stage.ps1")
	if err = os.WriteFile(path, program, 0600); err != nil {
		return err
	}
	if cwd == "" {
		cwd = dir
	}
	cmd := subprocess.CommandContext(ctx, pwsh, "-NoLogo", "-NoProfile", "-NonInteractive", "-File", path)
	cmd.Dir = cwd
	cmd.Env = environment()
	cmd.Stdin = bytes.NewReader(data)
	cmd.Stdout = output
	// Never relay raw tool errors. They may contain user paths or source.
	cmd.WaitDelay = 2 * time.Second
	err = cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err == nil {
		return nil
	}
	if cmd.ProcessState != nil {
		switch code := cmd.ProcessState.ExitCode(); code {
		case 7:
			return errors.New("this T400 operation requires PowerShell 7")
		case 10, 11, 12:
			return fmt.Errorf("%s failed during T400 compilation. Check the source and Android tools", stages[code-10])
		}
	}
	return errors.New("the T400 script could not run. Check PowerShell 7 and your computer's script policy")
}

var stages = [...]string{"javac", "jar", "d8", "done"}

// The compiler may announce only the expected stages in order. Never echo
// arbitrary output into the desktop activity log, even on a script failure.
type progress struct {
	log   func(string)
	line  []byte
	index int
}

var errProgress = errors.New("unexpected progress from the T400 compiler")

func (p *progress) Write(b []byte) (int, error) {
	for i, c := range b {
		if c != '\n' {
			if len(p.line) >= 16 {
				return i, errProgress
			}
			p.line = append(p.line, c)
			continue
		}
		if p.index == len(stages) || strings.TrimSuffix(string(p.line), "\r") != stages[p.index] {
			return i, errProgress
		}
		if p.index < len(stages)-1 && p.log != nil {
			p.log(stages[p.index])
		}
		p.index++
		p.line = p.line[:0]
	}
	return len(b), nil
}

// Compile executes only the Java-to-DEX portion of the embedded builder.
func Compile(ctx context.Context, pwsh, workDir string, input any, log func(string)) error {
	if !filepath.IsAbs(workDir) {
		return errors.New("T400 compilation requires an absolute build directory")
	}
	p := &progress{log: log}
	if err := invoke(ctx, pwsh, workDir, compiler, input, p); err != nil {
		return err
	}
	if p.index != len(stages) || len(p.line) != 0 {
		return errProgress
	}
	return nil
}
