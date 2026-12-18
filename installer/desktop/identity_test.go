package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/app"
	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/toolchain"
)

func TestFirstInstallAndRecovery(t *testing.T) {
	s := newTestSession(t)
	if err := os.MkdirAll(filepath.Join(s.root, "build", "reports"), 0700); err != nil {
		t.Fatal(err)
	}
	if mode := s.Settings().KeyMode; mode != "none" {
		t.Fatal("a compatibility report blocked initial setup")
	}
	if result := s.Identity("prepare", "", "", ""); result.Error == "" || s.pending != nil {
		t.Fatal("created key without checked head unit")
	}
	id := ownerIdentity{Key: []byte("a private test key"), Password: "a private password", Alias: ownerAlias}
	s.pending = &id
	if result := s.Identity("cancel", "", "", ""); !result.Cancelled || s.pending != nil {
		t.Fatal("cancel retained pending key")
	}
	s.pending = &id
	const pass = "sample local passphrase"
	if r := s.Identity("save", "", "", pass); r.Error != "" {
		t.Fatal(r.Error)
	}
	if !s.Settings().Unlocked || s.keyMode() != "passphrase" {
		t.Fatal("key not saved")
	}
	s.owner = nil
	if s.Identity("prepare", "", "", "").Need != "unlock" {
		t.Fatal("missing local passphrase prompt")
	}
	if s.Identity("unlock", "", "", "incorrect passphrase").Error == "" || s.owner != nil {
		t.Fatal("wrong password accepted")
	}
	r := s.Identity("unlock", "", "", pass)
	if r.Error != "" || s.owner == nil || !bytes.Equal(s.owner.Key, id.Key) {
		t.Fatal("unable to recover saved key")
	}
	public, err := json.Marshal([]any{s.Settings(), r, s.Run(app.Request{Action: "doctor"})})
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{pass, id.Password, string(id.Key), id.Alias} {
		if strings.Contains(string(public), value) {
			t.Fatal("exposed key data")
		}
	}
	if s.Identity("kit", "", "", "").Error == "" {
		t.Fatal("allowed a saved key to be replaced")
	}
	if err := os.Rename(filepath.Join(s.signingDir(), vaultFile), filepath.Join(s.home, "moved.vault")); err != nil {
		t.Fatal(err)
	}
	if s.keyMode() != "missing" || s.Identity("prepare", "", "", "").Error == "" {
		t.Fatal("would replace missing key")
	}
}

func TestTesterKitKeyIsExplicit(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "owner-signing.p12")
	if err := os.WriteFile(name, []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readOwnerKey(name, "", "", true); err == nil {
		t.Fatal("missing companion accepted")
	}
	if err := os.WriteFile(filepath.Join(dir, "owner-signing.pass"), []byte("\ufeffkit-test\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if id, err := readOwnerKey(name, "", "", true); err != nil || id.Password != "kit-test" || id.Alias != ownerAlias {
		t.Fatal("failed to read the selected pair")
	}
	if id, err := readOwnerKey(name, "manual-test", "custom", false); err != nil || id.Password != "manual-test" || id.Alias != "custom" {
		t.Fatal("unexpected companion access")
	}
	if _, err := readOwnerKey(filepath.Join(dir, "other.p12"), "", "", true); err == nil {
		t.Fatal("accepted another path")
	}
}

func TestJavaIdentityRoundTrip(t *testing.T) {
	if toolchain.Discover("").JavaHome == "" {
		t.Skip("requires JDK 17")
	}
	id, err := makeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if err = checkIdentity(id); err != nil {
		t.Fatal(err)
	}
	id.Password = "incorrect"
	if err = checkIdentity(id); err == nil || strings.Contains(err.Error(), id.Password) {
		t.Fatal("wrong password accepted or disclosed")
	}
}
