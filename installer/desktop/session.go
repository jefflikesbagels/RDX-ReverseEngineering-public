package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/app"
	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/artifact"
	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/build"
	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/toolchain"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed bundle/receiver.zip
var receiverSeed []byte

// The only installable files are
// the bundled diagnostic and the receiver built in this session.
type Installer struct {
	ctx                 context.Context
	engine              app.Engine
	mu                  sync.Mutex
	home, root, bundled string
	source              []byte
	built               artifact.APK
	checked             string
	owner, pending      *ownerIdentity
}

type Settings struct {
	NixSDKAvailable bool          `json:"nixSDKAvailable"`
	Version         string        `json:"version"`
	Root            string        `json:"root"`
	Home            string        `json:"home"`
	Nix             bool          `json:"nix"`
	Project         projectStatus `json:"project"`
	KeyMode         string        `json:"keyMode"`
	Unlocked        bool          `json:"unlocked"`
}

type Response struct {
	Result app.Result `json:"result"`
	Error  string     `json:"error,omitempty"`
}

func newInstaller(home string) (*Installer, error) {
	return newBundledInstaller(home, receiverSeed)
}

// All caller-selected file paths are excluded from receiver preparation.
func newBundledInstaller(home string, source []byte) (*Installer, error) {
	if fmt.Sprintf("%x", sha256.Sum256(diagnostic)) != artifact.DiagnosticHash {
		return nil, errors.New("damaged diagnostic bundle")
	}
	if err := os.MkdirAll(home, 0700); err != nil {
		return nil, err
	}
	root, _, err := prepareBundledProject(home, source)
	if err != nil {
		// Diagnostics has its own pinned package and does not depend on the receiver.
		root = home
		source = nil
	}
	folder, err := os.MkdirTemp("", "hackura-session-*")
	if err != nil {
		return nil, err
	}
	path := filepath.Join(folder, "headunit-diagnostics-0.1.0.apk")
	if err = os.WriteFile(path, diagnostic, 0600); err != nil {
		os.RemoveAll(folder)
		return nil, err
	}
	return &Installer{root: root, home: home, bundled: path, source: source, engine: app.Engine{Bundled: true}}, nil
}

func (s *Installer) cleanup() { os.RemoveAll(filepath.Dir(s.bundled)) }

func (s *Installer) beforeClose(ctx context.Context) bool {
	if !s.mu.TryLock() {
		wr.EventsEmit(ctx, "progress", "Wait for the current operation to finish before closing.")
		return true
	}
	s.mu.Unlock()
	return false
}

func (s *Installer) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := os.Stat("/etc/NIXOS")
	return Settings{NixSDKAvailable: toolchain.NixSDKAvailable(), Version: app.Version, Root: s.root, Home: s.home, Nix: runtime.GOOS == "linux" && err == nil,
		Project: s.project(), KeyMode: s.keyMode(), Unlocked: s.owner != nil}
}

// Only fixed documentation URLs may open outside the application.
func (s *Installer) Help(topic string) {
	links := map[string]string{
		"license": "https://developer.android.com/studio#terms",
		"usb":     "https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/developer-mode.md",
		"help":    "https://github.com/jefflikesbagels/hackura-docs",
		"nix":     "https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/nixos.md",
	}
	if url := links[topic]; url != "" {
		wr.BrowserOpenURL(s.ctx, url)
	}
}

func (s *Installer) project() projectStatus {
	status, err := verifyBundledProject(s.root, s.source)
	if err != nil {
		return projectStatus{Missing: []string{"Verified embedded receiver source"}}
	}
	return status
}

func (s *Installer) Run(req app.Request) Response {
	if !s.mu.TryLock() {
		return Response{Error: "Wait for the current action to finish."}
	}
	defer s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	req.Root = s.root
	diag := req.Target == "diagnostic"
	if !diag && req.APK != "" {
		return Response{Error: "Build Hackura from source in this wizard."}
	}
	req.APK = ""
	switch req.Action {
	case "verify", "install":
		if diag {
			req.APK = s.bundled
			data, err := os.ReadFile(s.bundled)
			if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != artifact.DiagnosticHash {
				return Response{Error: "The diagnostic package changed. Close and reopen Hackura."}
			}
		} else {
			if !s.project().Ready {
				s.built = artifact.APK{}
				s.engine = app.Engine{Bundled: true}
				return Response{Error: "This source bundle cannot install a receiver. The projection runtime is unavailable or the source changed."}
			}
			if req.Action == "verify" || s.built.Path == "" {
				return Response{Error: "Build Hackura from source first. The build verifies the receiver automatically."}
			}
			req.APK = s.built.Path
		}
	case "compile":
		s.built = artifact.APK{}
		s.engine = app.Engine{Bundled: true}
		if req.Target != "hackura" || !s.project().Source {
			return Response{Error: "Could not verify the included receiver source. Reopen Hackura and try again."}
		}
	case "build":
		s.built = artifact.APK{}
		if req.Target != "hackura" || !s.project().Ready {
			return Response{Error: "This source bundle cannot produce an installable receiver. Use the source build check or try Diagnostics."}
		}
		if s.checked == "" || s.owner == nil || !s.hasSavedKey() {
			return Response{Error: "Check your head unit and unlock your saved signing key before building."}
		}
	case "auto":
		return Response{Error: "Use Build Hackura from source, then Review install."}
	}
	log := func(text string) {
		if s.ctx != nil {
			wr.EventsEmit(s.ctx, "progress", text)
		}
	}
	var result app.Result
	var err error
	if req.Action == "compile" {
		tools := toolchain.Discover("")
		log("Running the embedded T400 Java compiler with PowerShell 7")
		if err = build.CompileSourceHybrid(ctx, s.root, tools.JavaHome, tools.SDK, tools.PowerShell, log); err == nil {
			result.Summary = "Source build passed. No APK was created. Android Auto requires the missing projection runtime."
		}
	} else if req.Action == "build" {
		result, err = s.buildReceiver(ctx, req, log)
	} else {
		result, err = s.engine.Run(ctx, req, log)
	}
	if req.Action == "doctor" && result.Tools != nil && !s.project().Ready {
		if result.Tools.ADB == "" {
			result.Summary = "Set up ADB for USB connection checks."
		} else {
			result.Summary = "ADB is ready for connection checks and Diagnostics."
		}
	}
	if req.Action == "check" || req.Action == "compat" {
		s.checked = ""
		if err == nil && result.Car != nil && result.Car.Compatible {
			s.checked = result.Car.Serial
		}
	}
	if err != nil {
		if req.Action == "install" && !diag && result.APK == nil {
			s.built = artifact.APK{}
			return Response{Error: err.Error() + ". Build from source again."}
		}
		return Response{result, err.Error()}
	}
	if req.Action == "install" && !diag {
		// The engine re-verifies the file for review and snapshots the exact
		// reviewed bytes on confirmation. Bind that review to our own build.
		if result.APK == nil || result.APK.Path != s.built.Path || result.APK.SHA256 != s.built.SHA256 {
			s.engine = app.Engine{Bundled: true}
			s.built = artifact.APK{}
			return Response{Error: "The receiver is missing or no longer matches this build. Build from source again."}
		}
	}
	if req.Action == "build" && result.APK != nil {
		s.built = *result.APK
	}
	if req.Action == "install" && (s.checked == "" || result.Car == nil || result.Car.Serial != s.checked) {
		s.engine = app.Engine{Bundled: true}
		s.checked = ""
		return Response{Error: "Check the connected head unit again before installing."}
	}
	return Response{Result: result}
}
