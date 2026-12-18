package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/toolchain"
	"golang.org/x/sys/unix"
)

type secretService func(action string, ref, input []byte) ([]byte, error)

func systemProtector() keyProtector { return secretService(secretCommand) }

// Never invoke a helper from the project, Downloads or an arbitrary PATH
// entry. The Nix wrapper can supply libsecret in the immutable Nix store.
func secretToolPath() string {
	for _, dir := range append([]string{"/usr/bin", "/bin", "/run/current-system/sw/bin"}, filepath.SplitList(os.Getenv("PATH"))...) {
		if !filepath.IsAbs(dir) {
			continue
		}
		candidate := filepath.Join(dir, "secret-tool")
		if !strings.HasPrefix(candidate, "/nix/store/") && candidate != "/usr/bin/secret-tool" &&
			candidate != "/bin/secret-tool" && candidate != "/run/current-system/sw/bin/secret-tool" {
			continue
		}
		path, err := filepath.EvalSymlinks(candidate)
		if err != nil {
			continue
		}
		nix, _ := filepath.Match("/nix/store/*-libsecret-*/bin/secret-tool", path)
		if path == "/usr/bin/secret-tool" || path == "/bin/secret-tool" || nix {
			return path
		}
	}
	return ""
}

func newSecretCommand(ctx context.Context, path, action string, ref, input []byte) *exec.Cmd {
	args := []string{action}
	if action == "store" {
		args = append(args, "--label=Hackura desktop signing key")
	}
	args = append(args, "application", "hackura", "identity", hex.EncodeToString(ref))
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = toolchain.PublicEnv()
	cmd.WaitDelay = time.Second
	if input != nil {
		cmd.Stdin = bytes.NewReader(input)
	}
	return cmd
}

func secretCommand(action string, ref, input []byte) ([]byte, error) {
	path := secretToolPath()
	if path == "" || len(ref) != 16 {
		return nil, errVaultLocked
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := newSecretCommand(ctx, path, action, ref, input)
	var out secretOutput
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		clear(out)
		return nil, errVaultLocked
	}
	return out, nil
}

// secret-tool prints only the 64 hex characters and an optional newline.
type secretOutput []byte

func (out *secretOutput) Write(p []byte) (int, error) {
	if len(*out)+len(p) > 66 {
		return 0, errVaultLocked
	}
	*out = append(*out, p...)
	return len(p), nil
}

func (p secretService) protect(key []byte) ([]byte, error) {
	ref := make([]byte, 16)
	rand.Read(ref)
	encoded := hex.AppendEncode(nil, key)
	defer clear(encoded)
	if _, err := p("store", ref, encoded); err != nil {
		return nil, err
	}
	// A successful store alone cannot establish that the item is retrievable.
	check, err := p.recover(ref)
	defer clear(check)
	if err != nil || !bytes.Equal(check, key) {
		p.discard(ref)
		return nil, errVaultLocked
	}
	return ref, nil
}

func (p secretService) recover(ref []byte) ([]byte, error) {
	encoded, err := p("lookup", ref, nil)
	defer clear(encoded)
	if err != nil {
		return nil, err
	}
	key, err := hex.AppendDecode(nil, bytes.TrimSpace(encoded))
	if err != nil || len(key) != 32 {
		clear(key)
		return nil, errVaultLocked
	}
	return key, nil
}

func (p secretService) discard(ref []byte) {
	_, _ = p("clear", ref, nil)
}

func publishVaultFile(from, to string) error {
	err := unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE)
	if errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EINVAL) || errors.Is(err, unix.EOPNOTSUPP) {
		return os.Link(from, to)
	}
	return err
}
