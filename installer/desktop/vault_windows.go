package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// DPAPI without CRYPTPROTECT_LOCAL_MACHINE binds to the current account.
type dpapiProtector struct{}

func systemProtector() keyProtector { return dpapiProtector{} }

func (dpapiProtector) protect(key []byte) ([]byte, error) {
	return vaultDPAPI(key, true)
}

func (dpapiProtector) recover(ref []byte) ([]byte, error) {
	return vaultDPAPI(ref, false)
}

// The wrapped key is in the vault itself. There is no external item to delete.
func (dpapiProtector) discard([]byte) {}

func vaultDPAPI(src []byte, protect bool) ([]byte, error) {
	if len(src) == 0 || len(src) > 4096 {
		return nil, errVaultInvalid
	}
	in := windows.DataBlob{Size: uint32(len(src)), Data: &src[0]}
	label := []byte(vaultMagic)
	purpose := windows.DataBlob{Size: uint32(len(label)), Data: &label[0]}
	var out windows.DataBlob
	var err error
	if protect {
		err = windows.CryptProtectData(&in, nil, &purpose, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, &purpose, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	buf := unsafe.Slice(out.Data, out.Size)
	defer clear(buf)
	return append([]byte(nil), buf...), nil
}

func publishVaultFile(from, to string) error {
	oldPath, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	newPath, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFile(oldPath, newPath)
}
