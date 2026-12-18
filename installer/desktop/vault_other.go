//go:build !windows && !linux

package main

import "os"

// Other desktop platforms can use a local passphrase.
type unavailableProtector struct{}

func systemProtector() keyProtector { return unavailableProtector{} }

func (unavailableProtector) protect([]byte) ([]byte, error) { return nil, errVaultLocked }
func (unavailableProtector) recover([]byte) ([]byte, error) { return nil, errVaultLocked }
func (unavailableProtector) discard([]byte)                 {}
func publishVaultFile(from, to string) error                { return os.Link(from, to) }
