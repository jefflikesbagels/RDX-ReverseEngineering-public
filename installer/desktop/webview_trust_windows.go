package main

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Verify the file, then read the publisher from the exact signing chain
// Authenticode accepted. An unrelated certificate in the file cannot qualify.
func verifyMicrosoft(path *uint16, file windows.Handle) error {
	info := windows.WinTrustFileInfo{
		Size:     uint32(unsafe.Sizeof(windows.WinTrustFileInfo{})),
		FilePath: path,
		File:     file,
	}
	data := windows.WinTrustData{
		Size:                            uint32(unsafe.Sizeof(windows.WinTrustData{})),
		UIChoice:                        windows.WTD_UI_NONE,
		UnionChoice:                     windows.WTD_CHOICE_FILE,
		StateAction:                     windows.WTD_STATEACTION_VERIFY,
		FileOrCatalogOrBlobOrSgnrOrCert: unsafe.Pointer(&info),
		ProvFlags:                       windows.WTD_REVOCATION_CHECK_CHAIN_EXCLUDE_ROOT | windows.WTD_DISABLE_MD2_MD4,
	}
	defer func() {
		data.StateAction = windows.WTD_STATEACTION_CLOSE
		_ = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, &data)
	}()
	if err := windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, &data); err != nil {
		return err
	}
	untrusted := errors.New("expected a verified Microsoft Corporation signer")
	trust := windows.NewLazySystemDLL("wintrust.dll")
	provider, _, _ := trust.NewProc("WTHelperProvDataFromStateData").Call(uintptr(data.StateData))
	if provider == 0 {
		return untrusted
	}
	signer, _, _ := trust.NewProc("WTHelperGetProvSignerFromChain").Call(provider, 0, 0, 0)
	if signer == 0 {
		return untrusted
	}
	leaf, _, _ := trust.NewProc("WTHelperGetProvCertFromChain").Call(signer, 0)
	if leaf == 0 {
		return untrusted
	}
	// Copy only the documented prefix of our own CRYPT_PROVIDER_CERT while
	// WinTrust still owns it. Do not cast an opaque uintptr to a Go pointer.
	var cert struct {
		Size    uint32
		Context *windows.CertContext
	}
	if err := windows.ReadProcessMemory(windows.CurrentProcess(), leaf, (*byte)(unsafe.Pointer(&cert)), unsafe.Sizeof(cert), nil); err != nil || cert.Context == nil {
		return untrusted
	}
	org := []byte("2.5.4.10\x00") // X.509 organizationName
	var name [128]uint16
	n := windows.CertGetNameString(cert.Context, windows.CERT_NAME_ATTR_TYPE, 0, unsafe.Pointer(&org[0]), &name[0], uint32(len(name)))
	if n != uint32(len("Microsoft Corporation")+1) || windows.UTF16ToString(name[:]) != "Microsoft Corporation" {
		return untrusted
	}
	return nil
}
