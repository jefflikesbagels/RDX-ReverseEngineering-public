package artifact

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/device"
	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/toolchain"
)

func TestCatalogIdentity(t *testing.T) {
	path := DefaultPath(filepath.Join("..", "..", ".."), true)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skip("public APK excluded by Nix source filter")
	}
	a, err := Verify(context.Background(), toolchain.Tools{}, path, device.DiagnosticPackage)
	if err != nil || a.SHA256 != DiagnosticHash {
		t.Fatalf("catalog: %v", err)
	}
	if _, err := Verify(context.Background(), toolchain.Tools{}, path, device.HackuraPackage); err == nil {
		t.Fatal("allowed diagnostic APK for receiver target")
	}
}
func TestPrivateSnapshot(t *testing.T) {
	src := filepath.Join(t.TempDir(), "a.apk")
	if err := os.WriteFile(src, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	hash, err := copyHash(src, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	a := APK{Path: src, SHA256: hash}
	path, closeCopy, err := a.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	defer closeCopy()
	if err = os.WriteFile(src, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "original" {
		t.Fatal("snapshot changed")
	}
	if _, _, err = a.Snapshot(); err == nil {
		t.Fatal("accepted changed APK")
	}
}
func TestLocalReceipt(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "signed.apk")
	if err := os.WriteFile(src, []byte("invalid file"), 0600); err != nil {
		t.Fatal(err)
	}
	hash, err := copyHash(src, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ receipt, msg string }{
		{"{}", "build.json"},
		{"\ufeff" + `{"label":"T400b","sha256":"` + hash + `"}`, "signature verification failed"},
		{`{"package":"wrong","sha256":"` + hash + `"}`, "build.json"},
	} {
		if err = os.WriteFile(filepath.Join(dir, "build.json"), []byte(tc.receipt), 0600); err != nil {
			t.Fatal(err)
		}
		_, err = Verify(context.Background(), toolchain.Tools{JavaHome: dir, SDK: dir}, src, device.HackuraPackage)
		if err == nil || !strings.Contains(err.Error(), tc.msg) {
			t.Errorf("got %v, expected %s", err, tc.msg)
		}
	}
}
