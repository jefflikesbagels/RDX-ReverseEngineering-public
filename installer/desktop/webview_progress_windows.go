package main

import (
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The WebView is not available to draw its own startup progress. Use the
// system shell's IProgressDialog, which pumps its messages on another thread.
func withRuntimeProgress(work func(status func(string)) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// S_FALSE means COM was already initialized on this thread.
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && err != syscall.Errno(1) {
		return work(func(string) {})
	}
	defer windows.CoUninitialize()
	class, _ := windows.GUIDFromString("{F8383852-FCD3-11D1-A6B9-006097DF5BD4}")
	iid, _ := windows.GUIDFromString("{EBBC7C04-315E-11D2-B62F-006097DF5BD4}")
	// IUnknown followed by IProgressDialog, as defined in shlobj_core.h.
	var dlg *struct {
		vt *struct {
			query, addRef, release, start, stop, title, animation, cancelled, progress, progress64, line uintptr
		}
	}
	const inprocServer = 1
	hr, _, _ := windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance").Call(
		uintptr(unsafe.Pointer(&class)), 0, inprocServer, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&dlg)))
	if hr != 0 || dlg == nil {
		return work(func(string) {})
	}
	ptr := uintptr(unsafe.Pointer(dlg))
	defer syscall.SyscallN(dlg.vt.release, ptr)
	title, _ := windows.UTF16PtrFromString("Hackura Desktop")
	detail, _ := windows.UTF16PtrFromString("Keep this window open. Setup may take a few minutes.")
	syscall.SyscallN(dlg.vt.title, ptr, uintptr(unsafe.Pointer(title)))
	status := func(message string) {
		line, _ := windows.UTF16PtrFromString(message)
		syscall.SyscallN(dlg.vt.line, ptr, 1, uintptr(unsafe.Pointer(line)), 0, 0)
	}
	status("Preparing Microsoft WebView2…")
	syscall.SyscallN(dlg.vt.line, ptr, 2, uintptr(unsafe.Pointer(detail)), 0, 0)
	const notime, marquee, nocancel = 0x4, 0x20, 0x40
	syscall.SyscallN(dlg.vt.start, ptr, 0, 0, notime|marquee|nocancel, 0)
	defer syscall.SyscallN(dlg.vt.stop, ptr)
	return work(status)
}
