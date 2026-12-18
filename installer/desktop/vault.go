package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// This value stays in the Go process. Never expose it through Wails, logs or
// build reports. The key is a password-protected PKCS#12 file.
type ownerIdentity struct {
	Key      []byte
	Password string
	Alias    string
}

const (
	vaultFile     = "owner-identity.vault"
	vaultMagic    = "Hackura signing key\x00\x01"
	vaultSystem   = byte(1)
	vaultLocal    = byte(2)
	vaultExport   = byte(3)
	maxVaultBytes = 12 << 20
)

var (
	errPassphraseRequired = errors.New("Enter a passphrase of at least 12 characters")
	errVaultInvalid       = errors.New("Invalid or damaged Hackura signing file")
	errVaultLocked        = errors.New("Cannot unlock the signing identity. Use the original account and unlock its keyring, or recover from a backup")
)

// Only the random 256-bit encryption key passes through the OS provider.
// The reference is public and may be stored beside the ciphertext.
type keyProtector interface {
	protect([]byte) ([]byte, error)
	recover([]byte) ([]byte, error)
	discard([]byte)
}

func (id ownerIdentity) valid() bool {
	return len(id.Key) > 0 && len(id.Key) <= 8<<20 &&
		len(id.Password) > 0 && len(id.Password) <= 4096 && utf8.ValidString(id.Password) &&
		!strings.ContainsAny(id.Password, "\x00\r\n") &&
		len(id.Alias) <= 1024 && strings.TrimSpace(id.Alias) != "" && utf8.ValidString(id.Alias) &&
		!strings.ContainsAny(id.Alias, "\x00\r\n")
}

func identityMode(dir string) (string, error) {
	file, err := readVault(filepath.Join(dir, vaultFile))
	if errors.Is(err, os.ErrNotExist) {
		return "none", nil
	}
	if err != nil {
		return "", err
	}
	switch file.kind {
	case vaultSystem:
		return "system", nil
	case vaultLocal:
		return "passphrase", nil
	default:
		return "", errVaultInvalid
	}
}

func saveIdentity(dir string, id ownerIdentity, passphrase string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return errors.New("Invalid signing folder")
	}
	kind := vaultSystem
	if passphrase != "" {
		kind = vaultLocal
	}
	return sealVault(filepath.Join(dir, vaultFile), id, kind, passphrase, systemProtector())
}

func loadIdentity(dir, passphrase string) (ownerIdentity, error) {
	return openVault(filepath.Join(dir, vaultFile), false, passphrase, systemProtector())
}

func writeBackup(path string, id ownerIdentity, passphrase string) error {
	return sealVault(path, id, vaultExport, passphrase, nil)
}

func readBackup(path, passphrase string) (ownerIdentity, error) {
	return openVault(path, true, passphrase, nil)
}

// Format v1 uses PBKDF2-HMAC-SHA256 with a new salt per file. Keep the cost
// fixed by format version, never by a value supplied by an imported file.
func vaultKDF(passphrase string, salt []byte) ([]byte, error) {
	if len(passphrase) > 4096 || !utf8.ValidString(passphrase) || utf8.RuneCountInString(passphrase) < 12 {
		return nil, errPassphraseRequired
	}
	return pbkdf2.Key(sha256.New, passphrase, salt, 600_000, 32)
}

func vaultCipher(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errVaultInvalid
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func sealVault(path string, id ownerIdentity, kind byte, passphrase string, provider keyProtector) (err error) {
	if !id.valid() {
		return errVaultInvalid
	}
	if _, err = os.Lstat(path); err == nil {
		return fmt.Errorf("This %w. Choose another name.", os.ErrExist)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var key, ref []byte
	if kind == vaultSystem {
		key = make([]byte, 32)
		rand.Read(key)
		ref, err = provider.protect(key)
		if err != nil {
			clear(key)
			return fmt.Errorf("System key storage is unavailable. %w", errPassphraseRequired)
		}
		defer func() {
			if err != nil {
				provider.discard(ref)
			}
		}()
	} else {
		ref = make([]byte, 16)
		rand.Read(ref)
		key, err = vaultKDF(passphrase, ref)
		if err != nil {
			return err
		}
	}
	defer clear(key)
	if len(ref) == 0 || len(ref) > 4096 {
		return errVaultInvalid
	}
	gcm, err := vaultCipher(key)
	if err != nil {
		return err
	}
	plain, err := json.Marshal(id)
	if err != nil {
		return errVaultInvalid
	}
	defer clear(plain)
	// Authenticate the version, purpose and entire salt or OS reference.
	header := append([]byte(vaultMagic), kind)
	header = binary.BigEndian.AppendUint16(header, uint16(len(ref)))
	header = append(header, ref...)
	ciphertext := gcm.Seal(nil, nil, plain, header)
	return publishVault(path, append(header, ciphertext...))
}

type vaultEnvelope struct {
	kind                    byte
	ref, header, ciphertext []byte
}

func readVault(path string) (vaultEnvelope, error) {
	var out vaultEnvelope
	info, err := os.Lstat(path)
	if err != nil {
		return out, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxVaultBytes {
		return out, errVaultInvalid
	}
	f, err := os.Open(path)
	if err != nil {
		return out, err
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(info, opened) {
		return out, errVaultInvalid
	}
	data, err := io.ReadAll(io.LimitReader(f, maxVaultBytes+1))
	const base = len(vaultMagic) + 3
	if err != nil || len(data) > maxVaultBytes || len(data) < base || !bytes.HasPrefix(data, []byte(vaultMagic)) {
		return out, errVaultInvalid
	}
	out.kind = data[len(vaultMagic)]
	n := int(binary.BigEndian.Uint16(data[base-2 : base]))
	if n < 1 || n > 4096 || len(data) <= base+n+28 || (out.kind != vaultSystem && n != 16) {
		return out, errVaultInvalid
	}
	out.header, out.ref, out.ciphertext = data[:base+n], data[base:base+n], data[base+n:]
	return out, nil
}

func openVault(path string, backup bool, passphrase string, provider keyProtector) (ownerIdentity, error) {
	var id ownerIdentity
	file, err := readVault(path)
	if err != nil {
		return id, err
	}
	var key []byte
	switch {
	case backup && file.kind == vaultExport, !backup && file.kind == vaultLocal:
		key, err = vaultKDF(passphrase, file.ref)
		if err != nil {
			return id, err
		}
	case !backup && file.kind == vaultSystem:
		key, err = provider.recover(file.ref)
		if err != nil {
			return id, errVaultLocked
		}
	default:
		return id, errVaultInvalid
	}
	defer clear(key)
	gcm, err := vaultCipher(key)
	if err != nil {
		return id, err
	}
	plain, err := gcm.Open(nil, nil, file.ciphertext, file.header)
	if err != nil {
		if file.kind == vaultSystem {
			return id, errVaultInvalid
		}
		return id, fmt.Errorf("Incorrect passphrase or damaged file. %w", errPassphraseRequired)
	}
	defer clear(plain)
	if json.Unmarshal(plain, &id) != nil || !id.valid() {
		return ownerIdentity{}, errVaultInvalid
	}
	return id, nil
}

// The final name appears only after all encrypted bytes are on disk. The
// platform's no-replace operation also protects against two simultaneous saves.
func publishVault(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".hackura-key-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return publishVaultFile(f.Name(), path)
}
