package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/app"
	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/build"
	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/subprocess"
	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/toolchain"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

const ownerAlias = "hackura-owner"

// KeyResult is the only signing data returned across the Wails bridge.
type KeyResult struct {
	Summary   string `json:"summary,omitempty"`
	Need      string `json:"need,omitempty"`
	Error     string `json:"error,omitempty"`
	Cancelled bool   `json:"cancelled,omitempty"`
}

func (s *Installer) signingDir() string { return filepath.Join(s.home, "Signing") }

func (s *Installer) keyMode() string {
	mode, err := identityMode(s.signingDir())
	if err != nil {
		return "error"
	}
	if mode == "none" {
		// An earlier managed build or a legacy workspace must never be
		// mistaken for a fresh profile after the vault goes missing.
		for _, path := range []string{filepath.Join(s.home, ".signing-initialized"), filepath.Join(s.home, "owner-key"), filepath.Join(s.root, "owner-key")} {
			if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
				return "missing"
			}
		}
		// Compatibility reports and logs share the build directory.
		// They are created before a first-time user has a signing key.
		entries, err := os.ReadDir(filepath.Join(s.root, "build"))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "error"
		}
		for _, entry := range entries {
			if entry.IsDir() && len(entry.Name()) >= 16 && entry.Name()[8] == '-' && entry.Name()[15] == '-' {
				return "missing"
			}
		}
	}
	return mode
}

func (s *Installer) hasSavedKey() bool {
	mode := s.keyMode()
	return mode == "passphrase" || mode == "system"
}

func keyError(err error) KeyResult { return KeyResult{Error: err.Error()} }

// Identity never accepts a path from JavaScript. The user chooses every
// external file in a native picker. A new key must be persisted before use.
func (s *Installer) Identity(action, password, alias, passphrase string) KeyResult {
	if !s.mu.TryLock() {
		return KeyResult{Error: "Wait for the current action to finish."}
	}
	defer s.mu.Unlock()
	if action != "save" {
		s.pending = nil
	}
	if action == "cancel" {
		return KeyResult{Cancelled: true}
	}
	mode := s.keyMode()
	if mode == "error" {
		return KeyResult{Error: "The signing file is unreadable. Keep it safe and restore your backup in a fresh computer account."}
	}
	if mode == "system" || mode == "passphrase" {
		switch action {
		case "prepare", "unlock", "backup":
		default:
			return KeyResult{Error: "There is already a saved signing key. It will not be overwritten."}
		}
		if s.owner == nil {
			if mode == "passphrase" && action != "unlock" {
				return KeyResult{Need: "unlock"}
			}
			id, err := loadIdentity(s.signingDir(), passphrase)
			if err != nil {
				return keyError(err)
			}
			s.owner = &id
		}
		if action == "backup" {
			path, err := wr.SaveFileDialog(s.ctx, wr.SaveDialogOptions{Title: "Save encrypted signing backup", DefaultFilename: "Hackura.hackura-key", Filters: []wr.FileFilter{{DisplayName: "Hackura backup", Pattern: "*.hackura-key"}}})
			if err != nil {
				return KeyResult{Error: "Could not open the backup picker."}
			}
			if path == "" {
				return KeyResult{Cancelled: true}
			}
			if !strings.EqualFold(filepath.Ext(path), ".hackura-key") {
				path += ".hackura-key"
			}
			if err = writeBackup(path, *s.owner, passphrase); err != nil {
				return keyError(err)
			}
			return KeyResult{Summary: "Encrypted backup saved. Keep the file and passphrase separately."}
		}
		return KeyResult{Summary: "Signing key unlocked."}
	}
	if action == "save" {
		if s.pending == nil || passphrase == "" {
			return KeyResult{Error: "Start signing setup again."}
		}
		return s.persist(*s.pending, passphrase)
	}
	var id ownerIdentity
	var err error
	switch action {
	case "prepare":
		if mode != "none" || s.owner != nil {
			return KeyResult{Error: "Your previous signing key is missing. Restore a backup or recover your original key."}
		}
		if err = s.checkFreshInstall(); err != nil {
			return keyError(err)
		}
		id, err = makeIdentity()
	case "kit", "restore", "legacy":
		if !s.project().Ready {
			return KeyResult{Error: "Key recovery is only needed for an installable receiver."}
		}
		filter := wr.FileFilter{DisplayName: "PKCS#12 signing key", Pattern: "*.p12"}
		title := "Select your original signing key"
		if action == "kit" {
			title = "Select owner-signing.p12 beside owner-signing.pass"
		}
		if action == "restore" {
			filter = wr.FileFilter{DisplayName: "Hackura backup", Pattern: "*.hackura-key"}
			title = "Restore an encrypted signing backup"
		}
		path, pickErr := wr.OpenFileDialog(s.ctx, wr.OpenDialogOptions{Title: title, Filters: []wr.FileFilter{filter}})
		if pickErr != nil {
			return KeyResult{Error: "Could not open the signing file picker."}
		}
		if path == "" {
			return KeyResult{Cancelled: true}
		}
		if action == "restore" {
			id, err = readBackup(path, passphrase)
		} else {
			id, err = readOwnerKey(path, password, alias, action == "kit")
		}
		if err == nil {
			err = checkIdentity(id)
		}
	default:
		return KeyResult{Error: "No signing key is available for this action."}
	}
	if err != nil {
		return keyError(err)
	}
	return s.persist(id, "")
}

func (s *Installer) checkFreshInstall() error {
	if s.checked == "" || !s.project().Ready {
		return errors.New("Check the head unit and complete the receiver project before creating a key.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	r, err := s.engine.Run(ctx, app.Request{Action: "check", Target: "hackura", Root: s.root}, nil)
	if err != nil || r.Car == nil || !r.Car.Compatible || r.Car.Serial != s.checked {
		s.checked = ""
		return errors.New("Could not confirm the same head unit. Check the connection again before creating a key.")
	}
	if r.Car.Hackura {
		return errors.New("Hackura is already installed. Restore a backup or recover the key used for the original installation.")
	}
	return nil
}

func (s *Installer) persist(id ownerIdentity, passphrase string) KeyResult {
	if err := saveIdentity(s.signingDir(), id, passphrase); err != nil {
		if passphrase == "" && errors.Is(err, errPassphraseRequired) {
			s.pending = &id
			return KeyResult{Need: "save"}
		}
		s.pending = nil
		return keyError(err)
	}
	s.pending = nil
	s.owner = &id
	f, err := os.OpenFile(filepath.Join(s.home, ".signing-initialized"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err == nil {
		f.Close()
	} else if !errors.Is(err, os.ErrExist) {
		return KeyResult{Error: "The key was saved, but the recovery marker could not be written. Back up the key before continuing."}
	}
	return KeyResult{Summary: "Signing key saved on this computer. Keep an encrypted backup for future updates."}
}

func readPrivateFile(path string, limit int64) ([]byte, error) {
	fail := errors.New("Choose an original, readable local signing file.")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > limit {
		return nil, fail
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fail
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) != info.Size() {
		return nil, fail
	}
	return b, nil
}

func readOwnerKey(path, password, alias string, kit bool) (ownerIdentity, error) {
	if !strings.EqualFold(filepath.Ext(path), ".p12") {
		return ownerIdentity{}, errors.New("Choose a PKCS#12 key (.p12).")
	}
	if kit {
		if filepath.Base(path) != "owner-signing.p12" {
			return ownerIdentity{}, errors.New("Choose the original owner-signing.p12 file.")
		}
		data, err := readPrivateFile(filepath.Join(filepath.Dir(path), "owner-signing.pass"), 4098)
		if err != nil {
			return ownerIdentity{}, errors.New("Missing owner-signing.pass. Keep the original pair together or use Import key with your password.")
		}
		password = strings.TrimRight(strings.TrimPrefix(string(data), "\ufeff"), "\r\n")
		clear(data)
		alias = ownerAlias
	}
	key, err := readPrivateFile(path, 8<<20)
	if err != nil {
		return ownerIdentity{}, err
	}
	id := ownerIdentity{Key: key, Alias: alias, Password: password}
	if !id.valid() {
		return ownerIdentity{}, errors.New("Check the key, alias and password.")
	}
	return id, nil
}

func makeIdentity() (ownerIdentity, error) {
	buf := make([]byte, 32)
	rand.Read(buf)
	id := ownerIdentity{Password: hex.EncodeToString(buf), Alias: ownerAlias}
	clear(buf)
	err := withKeyFile(id, func(path string) error {
		if err := runKeytool(path, id, "-genkeypair", "-keyalg", "RSA", "-keysize", "2048", "-validity", "3650", "-dname", "CN="+ownerAlias); err != nil {
			return err
		}
		var err error
		id.Key, err = readPrivateFile(path, 8<<20)
		return err
	})
	return id, err
}

func checkIdentity(id ownerIdentity) error {
	if !id.valid() {
		return errVaultInvalid
	}
	return withKeyFile(id, func(path string) error {
		// A throwaway certificate request proves the alias can sign. No
		// certificate request is sent anywhere or retained.
		return runKeytool(path, id, "-certreq", "-file", path+".csr")
	})
}

func runKeytool(path string, id ownerIdentity, args ...string) error {
	jdk := toolchain.Discover("").JavaHome
	if jdk == "" {
		return errors.New("Prepare JDK 17 on the Computer screen first.")
	}
	tool := filepath.Join(jdk, "bin", "keytool")
	if runtime.GOOS == "windows" {
		tool += ".exe"
	}
	const env = "HACKURA_SIGNING_PASSWORD"
	args = append(args, "-alias", id.Alias, "-storetype", "PKCS12", "-keystore", path, "-storepass:env", env, "-keypass:env", env)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := subprocess.CommandContext(ctx, tool, args...)
	cmd.Dir = filepath.Dir(path)
	cmd.Env = append(toolchain.PublicEnv(), env+"="+id.Password)
	if err := cmd.Run(); err != nil {
		if len(id.Key) > 0 {
			return errors.New("Unable to verify the signing key. Check the file, password and private key alias.")
		}
		return errors.New("Could not create the local signing key. Check JDK 17 and available disk space.")
	}
	return nil
}

// Only a password-protected PKCS#12 file is materialized temporarily. The
// private directory is discarded even when Java fails or a build is cancelled.
func withKeyFile(id ownerIdentity, run func(string) error) error {
	dir, err := os.MkdirTemp("", "hackura-sign-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "owner.p12")
	if len(id.Key) > 0 {
		if err = os.WriteFile(path, id.Key, 0600); err != nil {
			return err
		}
	}
	return run(path)
}

func (s *Installer) buildReceiver(ctx context.Context, req app.Request, log func(string)) (r app.Result, err error) {
	id := *s.owner
	err = withKeyFile(id, func(path string) error {
		var e error
		r, e = s.engine.RunWithSigning(ctx, req, build.Signing{KeyPath: path, Alias: id.Alias, Password: id.Password}, log)
		return e
	})
	return
}
