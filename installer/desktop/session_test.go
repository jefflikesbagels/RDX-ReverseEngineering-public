package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/app"
	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/artifact"
)

func newTestSession(t *testing.T) *Installer {
	t.Helper()
	s, err := newInstaller(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.cleanup)
	return s
}

func TestDesktopVerification(t *testing.T) {
	if err := selfTest(); err != nil {
		t.Fatal(err)
	}
	s := newTestSession(t)
	// A path passed directly from an untrusted UI request must never substitute
	// for the bundled diagnostic or the receiver built in this session.
	q := app.Request{Action: "verify", Target: "diagnostic", Root: "ignored", APK: "ignored.apk"}
	r := s.Run(q)
	if r.Error != "" || r.Result.APK == nil || r.Result.Root != s.root || r.Result.APK.SHA256 != artifact.DiagnosticHash || r.Result.APK.Path != s.bundled {
		t.Fatalf("bad verification: %+v", r)
	}
	if err := os.WriteFile(s.bundled, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.Run(q).Error, "changed") {
		t.Fatal("unexpected bundle accepted")
	}
	q.Target = "hackura"
	if s.Run(q).Error == "" {
		t.Fatal("accepted an external receiver")
	}
}

func TestChangingFolderCancelsPendingReview(t *testing.T) {
	s := newTestSession(t)
	s.checked = "checked-device"
	s.built = artifact.APK{Path: filepath.Join(s.home, "sample.apk"), SHA256: "original"}
	r := s.Run(app.Request{Action: "setup"})
	if r.Error != "" || r.Result.Ticket == "" {
		t.Fatal("setup should require review")
	}
	if _, err := s.importReceiver(fixtureArchive(t, "app-source/", projectFixture("replacement"))); err != nil {
		t.Fatal(err)
	}
	if s.built != (artifact.APK{}) || s.checked != "checked-device" {
		t.Fatal("folder selection should invalidate the package but retain the connection check")
	}
	if s.Run(app.Request{Action: "cancel", Ticket: r.Result.Ticket}).Error == "" {
		t.Fatal("review survived a folder change")
	}
}

func TestDesktopBuildRequiresCompleteProject(t *testing.T) {
	s := newTestSession(t)
	for _, action := range []string{"build", "auto"} {
		r := s.Run(app.Request{Action: action, Target: "hackura", Root: t.TempDir()})
		if r.Error == "" || r.Result.Ticket != "" {
			t.Fatalf("unexpected %s action", action)
		}
	}
	if _, err := s.Choose("unsupported"); err == nil {
		t.Fatal("accepted unknown picker")
	}
}

func TestBackgroundWorkBlocksNewActions(t *testing.T) {
	s := newTestSession(t)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Run(app.Request{Action: "doctor"}).Error == "" {
		t.Fatal("second action accepted")
	}
	if _, err := s.Choose("zip"); err == nil {
		t.Fatal("project changed while busy")
	}
}

func TestDesktopRejectsPrebuiltReceiver(t *testing.T) {
	s := newTestSession(t)
	if _, err := s.Choose("apk"); err == nil {
		t.Fatal("APK picker is still available")
	}
	s.root = t.TempDir()
	// An APK left in a project by an older kit must never become the desktop default.
	path := artifact.DefaultPath(s.root, false)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("prebuilt"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"verify", "install", "auto"} {
		for _, apk := range []string{"", path} {
			r := s.Run(app.Request{Action: action, Target: "hackura", APK: apk})
			if !strings.Contains(r.Error, "source") || r.Result.Ticket != "" || r.Result.APK != nil {
				t.Fatalf("unexpected %s result: %+v", action, r)
			}
		}
	}
}

func TestDesktopClearsStaleReceiver(t *testing.T) {
	for _, action := range []string{"build", "install"} {
		t.Run(action, func(t *testing.T) {
			s := newTestSession(t)
			s.root = t.TempDir()
			s.built = artifact.APK{Path: filepath.Join(s.root, "missing.apk"), SHA256: "original"}
			r := s.Run(app.Request{Action: action, Target: "hackura"})
			if r.Error == "" || r.Result.Ticket != "" || s.built != (artifact.APK{}) {
				t.Fatalf("failed %s left a usable receiver: %+v", action, r)
			}
			r = s.Run(app.Request{Action: "install", Target: "hackura"})
			if !strings.Contains(r.Error, "source") || r.Result.Ticket != "" {
				t.Fatal("could reuse a failed build")
			}
		})
	}
}
