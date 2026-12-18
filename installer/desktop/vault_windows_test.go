package main

import (
	"bytes"
	"testing"
)

// Exercise the real account-scoped Windows provider on the Windows runner.
// DPAPI stores no separate persistent keyring item.
func TestCurrentUserDPAPI(t *testing.T) {
	id := ownerIdentity{Alias: ownerAlias, Key: []byte("synthetic key bytes"), Password: "synthetic password"}
	dir := t.TempDir()
	if err := saveIdentity(dir, id, ""); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadIdentity(dir, "")
	if err != nil || !bytes.Equal(loaded.Key, id.Key) || loaded.Password != id.Password || loaded.Alias != id.Alias {
		t.Fatal("DPAPI round trip failed")
	}
}
