package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

const testVaultPassphrase = "a test passphrase only"

func vaultFixture() ownerIdentity {
	return ownerIdentity{[]byte("sample PKCS12 bytes"), "sample key password", "test signer"}
}

func TestVaultLocalAndBackup(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "private")
	if mode, err := identityMode(dir); mode != "none" || err != nil {
		t.Fatalf("unexpected initial mode %q, %v", mode, err)
	}
	id := vaultFixture()
	if err := saveIdentity(dir, id, testVaultPassphrase); err != nil {
		t.Fatal(err)
	}
	if mode, err := identityMode(dir); mode != "passphrase" || err != nil {
		t.Fatalf("local mode %q, %v", mode, err)
	}
	if err := saveIdentity(dir, id, "replacement passphrase"); !errors.Is(err, os.ErrExist) {
		t.Fatalf("existing identity not protected: %v", err)
	}
	for _, passphrase := range []string{"", "incorrect passphrase"} {
		if _, err := loadIdentity(dir, passphrase); !errors.Is(err, errPassphraseRequired) {
			t.Fatalf("expected a retry: %v", err)
		}
	}
	got, err := loadIdentity(dir, testVaultPassphrase)
	if err != nil || !reflect.DeepEqual(got, id) {
		t.Fatalf("wrong local identity: %v", err)
	}
	local := filepath.Join(dir, vaultFile)
	if _, err := readBackup(local, testVaultPassphrase); !errors.Is(err, errVaultInvalid) {
		t.Fatal("accepted local storage as a backup")
	}
	backup := filepath.Join(t.TempDir(), "copy.hackura-key")
	if err := writeBackup(backup, got, testVaultPassphrase); err != nil {
		t.Fatal(err)
	}
	if err := writeBackup(backup, got, "replacement passphrase"); !errors.Is(err, os.ErrExist) {
		t.Fatal("existing backup not protected")
	}
	if _, err := readBackup(backup, "incorrect password"); !errors.Is(err, errPassphraseRequired) {
		t.Fatalf("expected a backup passphrase retry: %v", err)
	}
	got, err = readBackup(backup, testVaultPassphrase)
	if err != nil || !reflect.DeepEqual(got, id) {
		t.Fatalf("wrong backup identity: %v", err)
	}
	var salt []byte
	for _, path := range []string{local, backup} {
		file, err := readVault(path)
		if err != nil || bytes.Equal(salt, file.ref) {
			t.Fatalf("invalid or reused salt: %v", err)
		}
		salt = file.ref
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{string(id.Key), base64.StdEncoding.EncodeToString(id.Key), id.Password, id.Alias, testVaultPassphrase} {
			if bytes.Contains(raw, []byte(secret)) {
				t.Fatal("stored unencrypted secret")
			}
		}
		if runtime.GOOS != "windows" {
			if st, err := os.Stat(path); err != nil || st.Mode().Perm()&0077 != 0 {
				t.Fatalf("file is not private: %v", err)
			}
		}
	}
}

func TestVaultRejectsTampering(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.hackura-key")
	if err := writeBackup(path, vaultFixture(), testVaultPassphrase); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 1
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readBackup(path, testVaultPassphrase); !errors.Is(err, errPassphraseRequired) {
		t.Fatal("failed to reject ciphertext change")
	}
	raw[len(raw)-1] ^= 1
	// The same KDF, salt and passphrase cannot defeat the purpose binding.
	raw[len(vaultMagic)] = vaultLocal
	if err := os.WriteFile(filepath.Join(dir, vaultFile), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadIdentity(dir, testVaultPassphrase); !errors.Is(err, errPassphraseRequired) {
		t.Fatal("failed to authenticate the purpose of a backup")
	}
}

func TestVaultRejectsInvalidInput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, vaultFile)
	for _, passphrase := range []string{"", strings.Repeat("é", 11), strings.Repeat("p", 4097)} {
		if err := writeBackup(path, vaultFixture(), passphrase); !errors.Is(err, errPassphraseRequired) {
			t.Fatalf("accepted invalid passphrase: %v", err)
		}
	}
	id := vaultFixture()
	id.Password += "\n"
	if err := saveIdentity(dir, id, testVaultPassphrase); !errors.Is(err, errVaultInvalid) {
		t.Fatal("invalid password accepted")
	}
	if err := os.WriteFile(path, []byte(vaultMagic), 0600); err != nil {
		t.Fatal(err)
	}
	if mode, err := identityMode(dir); mode == "none" || !errors.Is(err, errVaultInvalid) {
		t.Fatal("damaged identity mistaken for absent identity")
	}
	if err := os.Truncate(path, maxVaultBytes+1); err != nil {
		t.Fatal(err)
	}
	if _, err := readVault(path); !errors.Is(err, errVaultInvalid) {
		t.Fatal("accepted oversized file")
	}
}

// No test writes to the account's actual keyring.
type fakeVaultProvider struct {
	key               []byte
	locked, discarded bool
	beforePublish     func()
}

func (p *fakeVaultProvider) protect(key []byte) ([]byte, error) {
	if p.locked {
		return nil, errVaultLocked
	}
	p.key = bytes.Clone(key)
	if p.beforePublish != nil {
		p.beforePublish()
	}
	return []byte("sample reference"), nil
}

func (p *fakeVaultProvider) recover(ref []byte) ([]byte, error) {
	if p.locked || string(ref) != "sample reference" {
		return nil, errVaultLocked
	}
	return bytes.Clone(p.key), nil
}

func (p *fakeVaultProvider) discard(ref []byte) {
	p.discarded = string(ref) == "sample reference"
}

func TestVaultSystem(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, vaultFile)
	p := &fakeVaultProvider{locked: true}
	id := vaultFixture()
	if err := sealVault(path, id, vaultSystem, "", p); !errors.Is(err, errPassphraseRequired) {
		t.Fatalf("expected passphrase fallback: %v", err)
	}
	p.locked = false
	if err := sealVault(path, id, vaultSystem, "", p); err != nil {
		t.Fatal(err)
	}
	if mode, err := identityMode(dir); mode != "system" || err != nil {
		t.Fatalf("system mode %q, %v", mode, err)
	}
	file, err := os.ReadFile(path)
	if err != nil || len(p.key) != 32 || bytes.Contains(file, p.key) || p.discarded {
		t.Fatalf("incorrect key storage: %v", err)
	}
	if _, err := readBackup(path, testVaultPassphrase); !errors.Is(err, errVaultInvalid) {
		t.Fatal("accepted a system vault as a backup")
	}
	p.locked = true
	if _, err := openVault(path, false, "", p); !errors.Is(err, errVaultLocked) {
		t.Fatalf("locked identity should not trigger fallback: %v", err)
	}
	p.locked = false
	got, err := openVault(path, false, "", p)
	if err != nil || !reflect.DeepEqual(id, got) {
		t.Fatalf("wrong system identity: %v", err)
	}
	p.key[0] ^= 1
	if _, err := openVault(path, false, "", p); !errors.Is(err, errVaultInvalid) {
		t.Fatal("incorrect OS key accepted")
	}
}

func TestVaultPreservesConcurrentSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, vaultFile)
	p := &fakeVaultProvider{beforePublish: func() {
		if err := os.WriteFile(path, []byte("other process"), 0600); err != nil {
			t.Fatal(err)
		}
	}}
	if err := sealVault(path, vaultFixture(), vaultSystem, "", p); err == nil || !p.discarded {
		t.Fatal("expected rollback after competing save")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "other process" {
		t.Fatal("competing save was changed")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatal("temporary file left behind")
	}
}
