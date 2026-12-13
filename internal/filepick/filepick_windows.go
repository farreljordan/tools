//go:build windows

package filepick

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// This file uses the native Common Item Dialog (CLSID_FileOpenDialog) instead
// of spawning a PowerShell/WinForms helper. The dialog is rendered by the same
// process that owns the app window, on a thread explicitly marked per-monitor
// DPI aware, so it is crisp at 125% and 150% scaling and cannot be blurred by
// another process's DPI virtualization.
//
// We request IFileDialog rather than the derived IFileOpenDialog: every method
// this file needs (Show, SetFileTypes, SetOptions, SetTitle, GetResult) is on
// IFileDialog, and some Windows installations do not expose the derived IID
// through CoCreateInstance even though the coclass supports it.
//
// The method order below follows the COM interfaces:
//
//	IUnknown:        QueryInterface, AddRef, Release
//	IModalWindow:    Show
//	IFileDialog:     SetFileTypes, SetFileTypeIndex, GetFileTypeIndex,
//	                 Advise, Unadvise, SetOptions, GetOptions, ...
//
// IFileDialog::GetResult is method 20 and GetDisplayName is method 5 on
// IShellItem.
const (
	vtblRelease      = 2
	vtblShow         = 3
	vtblSetFileTypes = 4
	vtblSetTypeIndex = 5
	vtblSetOptions   = 9
	vtblSetTitle     = 17
	vtblGetResult    = 20
	vtblClose        = 23
	shellItemGetName = 5
	sigdnFileSysPath = 0x80058000
	fosForceFileSyst = 0x00000040
	fosFileMustExist = 0x00001000
	fosPathMustExist = 0x00000800
	hresultCancelled = 0x800704C7

	coinitApartmented = windows.COINIT_APARTMENTTHREADED
)

var (
	clsidFileOpenDialog = windows.GUID{
		Data1: 0xDC1C5A9C, Data2: 0xE88A, Data3: 0x4DDE,
		Data4: [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7},
	}
	iidIFileDialog = windows.GUID{
		Data1: 0x42F85136, Data2: 0xDB7E, Data3: 0x439C,
		Data4: [8]byte{0x85, 0xF1, 0xE4, 0x07, 0x5D, 0x13, 0x5F, 0xC8},
	}
	ole32  = windows.NewLazySystemDLL("ole32.dll")
	user32 = windows.NewLazySystemDLL("user32.dll")

	procCoCreateInstance             = ole32.NewProc("CoCreateInstance")
	procSetThreadDpiAwarenessContext = user32.NewProc("SetThreadDpiAwarenessContext")
)

// comDlgFilterSpec is COMDLG_FILTERSPEC { LPCWSTR pszName; LPCWSTR pszSpec; }.
type comDlgFilterSpec struct {
	Name *uint16
	Spec *uint16
}

func open(title string, f Filter) (string, error) {
	// The goroutine is locked to this OS thread for the lifetime of the modal
	// dialog. Locking also keeps the thread's DPI awareness context stable.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// Gio sets the window thread to per-monitor-v2 awareness. The dialog runs
	// on this goroutine's thread, so give it the same context before any COM
	// object or window is created; otherwise Windows virtualizes it at 96 DPI.
	procSetThreadDpiAwarenessContext.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2

	if err := windows.CoInitializeEx(0, coinitApartmented); err != nil {
		// S_FALSE means COM was already initialized on this thread; that still
		// requires a matching CoUninitialize.
		if !errors.Is(err, syscall.Errno(1)) {
			return "", fmt.Errorf("file dialog: initialize COM: %w", err)
		}
	}
	defer windows.CoUninitialize()

	dialog, err := newFileDialog()
	if err != nil {
		return "", err
	}
	defer comRelease(dialog)
	if err := configureDialog(dialog, title, f); err != nil {
		return "", err
	}

	// An owner makes the dialog modal and centers it over the app instead of
	// wherever the shell last remembered.
	owner := windows.GetForegroundWindow()
	hr := comCall(dialog, vtblShow, uintptr(owner))
	if uint32(hr) == hresultCancelled {
		return "", ErrCancelled
	}
	if failed(hr) {
		return "", hresultError("show dialog", hr)
	}

	var item unsafe.Pointer
	hr = comCall(dialog, vtblGetResult, uintptr(unsafe.Pointer(&item)))
	if failed(hr) || item == nil {
		return "", hresultError("read result", hr)
	}
	defer comRelease(item)

	var name *uint16
	hr = comCall(item, shellItemGetName, sigdnFileSysPath, uintptr(unsafe.Pointer(&name)))
	if failed(hr) || name == nil {
		return "", hresultError("read path", hr)
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(name))
	path := windows.UTF16PtrToString(name)
	if path == "" {
		return "", ErrCancelled
	}
	return path, nil
}

// newFileDialog creates the File Open coclass as an IFileDialog. COM must
// already be initialized on the calling thread.
func newFileDialog() (unsafe.Pointer, error) {
	var dialog unsafe.Pointer
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidFileOpenDialog)),
		0,
		windows.CLSCTX_INPROC_SERVER,
		uintptr(unsafe.Pointer(&iidIFileDialog)),
		uintptr(unsafe.Pointer(&dialog)),
	)
	if failed(hr) || dialog == nil {
		return nil, hresultError("create dialog", hr)
	}
	return dialog, nil
}

// configureDialog sets the filters, options and title. It is separate from
// open so the COM plumbing can be tested without showing a modal window.
func configureDialog(dialog unsafe.Pointer, title string, f Filter) error {
	// File type filters. The strings must stay reachable until SetFileTypes
	// returns; the dialog copies them.
	var specs []comDlgFilterSpec
	if len(f.Exts) > 0 {
		pats := make([]string, len(f.Exts))
		for i, e := range f.Exts {
			pats[i] = "*." + e
		}
		name, err := windows.UTF16PtrFromString(f.Name)
		if err != nil {
			return err
		}
		spec, err := windows.UTF16PtrFromString(joinPatterns(pats))
		if err != nil {
			return err
		}
		specs = append(specs, comDlgFilterSpec{Name: name, Spec: spec})
	}
	allName, err := windows.UTF16PtrFromString("All files")
	if err != nil {
		return err
	}
	allSpec, err := windows.UTF16PtrFromString("*.*")
	if err != nil {
		return err
	}
	specs = append(specs, comDlgFilterSpec{Name: allName, Spec: allSpec})
	if hr := comCall(dialog, vtblSetFileTypes, uintptr(len(specs)), uintptr(unsafe.Pointer(&specs[0]))); failed(hr) {
		return hresultError("set file types", hr)
	}
	comCall(dialog, vtblSetTypeIndex, 1)
	runtime.KeepAlive(specs)

	options := uintptr(fosForceFileSyst | fosFileMustExist | fosPathMustExist)
	if hr := comCall(dialog, vtblSetOptions, options); failed(hr) {
		return hresultError("set options", hr)
	}

	if title != "" {
		titlePtr, err := windows.UTF16PtrFromString(title)
		if err != nil {
			return err
		}
		if hr := comCall(dialog, vtblSetTitle, uintptr(unsafe.Pointer(titlePtr))); failed(hr) {
			return hresultError("set title", hr)
		}
		runtime.KeepAlive(titlePtr)
	}
	return nil
}

// joinPatterns turns {"json"} into "*.json" and {"png","jpg"} into
// "*.png;*.jpg", the format COMDLG_FILTERSPEC expects.
func joinPatterns(pats []string) string {
	out := ""
	for i, p := range pats {
		if i > 0 {
			out += ";"
		}
		out += p
	}
	return out
}

// comCall invokes method on a COM object. The first vtable slot is
// QueryInterface, so method 0..2 are IUnknown.
func comCall(obj unsafe.Pointer, method int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, uintptr(method)*unsafe.Sizeof(uintptr(0))))
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, uintptr(obj))
	all = append(all, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	return r
}

func comRelease(obj unsafe.Pointer) {
	if obj != nil {
		comCall(obj, vtblRelease)
	}
}

func failed(hr uintptr) bool { return int32(uint32(hr)) < 0 }

func hresultError(what string, hr uintptr) error {
	return fmt.Errorf("file dialog: %s failed (HRESULT 0x%08X)", what, uint32(hr))
}
