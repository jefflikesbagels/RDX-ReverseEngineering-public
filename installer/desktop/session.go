package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/app"
	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/artifact"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

// The wizard accepts a project directory. The only installable files are
// the bundled diagnostic and the receiver built in this session.
type Installer struct {
	ctx                 context.Context
	engine              app.Engine
	mu                  sync.Mutex
	home, root, bundled string
	built               artifact.APK
	checked             string
}

type Settings struct {
	Version string `json:"version"`
	Root    string `json:"root"`
	Home    string `json:"home"`
	Nix     bool   `json:"nix"`
}

type Response struct {
	Result app.Result `json:"result"`
	Error  string     `json:"error,omitempty"`
}

func newInstaller(home string) (*Installer, error) {
	if fmt.Sprintf("%x", sha256.Sum256(diagnostic)) != artifact.DiagnosticHash {
		return nil, errors.New("damaged diagnostic bundle")
	}
	if err := os.MkdirAll(home, 0700); err != nil {
		return nil, err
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
	return &Installer{root: home, home: home, bundled: path}, nil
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
	return Settings{app.Version, s.root, s.home, runtime.GOOS == "linux" && err == nil}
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

func (s *Installer) Choose(kind string) (string, error) {
	if !s.mu.TryLock() {
		return "", errors.New("another operation is in progress")
	}
	defer s.mu.Unlock()
	var path string
	var err error
	switch kind {
	case "project":
		path, err = wr.OpenDirectoryDialog(s.ctx, wr.OpenDialogOptions{Title: "Choose a prepared project you trust"})
	case "default":
		path = s.home
	default:
		return "", errors.New("unknown selection")
	}
	if err != nil || path == "" {
		return "", err
	}
	s.root = path
	s.built = artifact.APK{}
	s.engine = app.Engine{}
	return path, nil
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
			if req.Action == "verify" || s.built.Path == "" {
				return Response{Error: "Build Hackura from source first. The build verifies the receiver automatically."}
			}
			req.APK = s.built.Path
		}
	case "build":
		s.built = artifact.APK{}
		if req.Target != "hackura" || s.root == s.home {
			return Response{Error: "Choose a prepared Hackura source project first."}
		}
	case "auto":
		return Response{Error: "Use Build from source, then Review install."}
	}
	log := func(text string) {
		if s.ctx != nil {
			wr.EventsEmit(s.ctx, "progress", text)
		}
	}
	result, err := s.engine.Run(ctx, req, log)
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
			s.engine = app.Engine{}
			s.built = artifact.APK{}
			return Response{Error: "The receiver is missing or no longer matches this build. Build from source again."}
		}
	}
	if req.Action == "build" && result.APK != nil {
		s.built = *result.APK
	}
	if req.Action == "install" && (s.checked == "" || result.Car == nil || result.Car.Serial != s.checked) {
		s.engine = app.Engine{}
		s.checked = ""
		return Response{Error: "Check the connected head unit again before installing."}
	}
	return Response{Result: result}
}
