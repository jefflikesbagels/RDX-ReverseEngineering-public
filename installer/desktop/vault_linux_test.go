package main

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestSecretToolUsesOnlyStdinForSecrets(t *testing.T) {
	t.Setenv("HACKURA_SIGNING_PASSWORD", "private-example")
	t.Setenv("RDX_DIAGNOSTIC_SIGNING_PASSWORD", "private-example")
	input := []byte(strings.Repeat("fc", 32))
	// Inspect the command without starting a process or touching a keyring.
	cmd := newSecretCommand(t.Context(), "/unused/secret-tool", "store", make([]byte, 16), input)
	if cmd.Env == nil {
		t.Fatal("inherited unfiltered environment")
	}
	for _, parts := range [][]string{cmd.Args, cmd.Env} {
		for _, s := range parts {
			if strings.Contains(s, "private-example") || strings.Contains(s, string(input)) {
				t.Fatal("secret exposed by the command")
			}
		}
	}
	if got, err := io.ReadAll(cmd.Stdin); err != nil || !bytes.Equal(got, input) {
		t.Fatal("invalid stdin")
	}
}

func TestSecretToolBoundsOutput(t *testing.T) {
	var out secretOutput
	if _, err := out.Write(make([]byte, 66)); err != nil {
		t.Fatal(err)
	}
	if _, err := out.Write([]byte("extra")); err == nil || len(out) != 66 {
		t.Fatal("accepted oversized tool output")
	}
}

func TestSecretServiceVerifiesAnIndependentItemBeforeUse(t *testing.T) {
	items := map[string][]byte{}
	locked := false
	service := secretService(func(action string, ref, input []byte) ([]byte, error) {
		if len(ref) != 16 {
			t.Fatal("unexpected item identifier")
		}
		id := string(ref)
		switch action {
		case "store":
			if _, ok := items[id]; ok || len(input) != 64 {
				t.Fatal("reused item or malformed key")
			}
			items[id] = bytes.Clone(input)
		case "lookup":
			if locked {
				return nil, errVaultLocked
			}
			return append(bytes.Clone(items[id]), '\n'), nil
		case "clear":
			delete(items, id)
		default:
			t.Fatal("unsupported action")
		}
		return nil, nil
	})
	key := bytes.Repeat([]byte{0x77}, 32)
	ref, err := service.protect(key)
	if err != nil || len(items) != 1 {
		t.Fatalf("store failed: %v", err)
	}
	locked = true
	if _, err := service.protect(key); err == nil || len(items) != 1 {
		t.Fatal("failed verification should remove only its new item")
	}
	locked = false
	if got, err := service.recover(ref); err != nil || !bytes.Equal(got, key) {
		t.Fatal("original key lost")
	}
	items[string(ref)] = []byte("invalid")
	if _, err := service.recover(ref); err == nil {
		t.Fatal("accepted malformed secret")
	}
}
