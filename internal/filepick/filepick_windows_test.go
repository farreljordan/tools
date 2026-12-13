//go:build windows

package filepick

import (
	"errors"
	"runtime"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

// TestNativeDialogPlumbing exercises the COM vtable calls without showing a
// modal window. A wrong method index usually returns E_INVALIDARG or crashes,
// so this catches the plumbing before a user ever opens the picker.
func TestNativeDialogPlumbing(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil {
		if !errors.Is(err, syscall.Errno(1)) { // S_FALSE: already initialized
			t.Fatalf("CoInitializeEx: %v", err)
		}
	}
	defer windows.CoUninitialize()

	for _, tc := range []struct {
		title string
		f     Filter
	}{
		{"Open a JSON file", JSON},
		{"Open an image", Images},
	} {
		dialog, err := newFileDialog()
		if err != nil {
			t.Fatal(err)
		}
		if err := configureDialog(dialog, tc.title, tc.f); err != nil {
			comRelease(dialog)
			t.Fatal(err)
		}
		comCall(dialog, vtblClose)
		comRelease(dialog)
	}
}

func TestJoinPatterns(t *testing.T) {
	for _, tc := range []struct {
		in   []string
		want string
	}{
		{[]string{"*.json"}, "*.json"},
		{[]string{"*.png", "*.jpg"}, "*.png;*.jpg"},
	} {
		if got := joinPatterns(tc.in); got != tc.want {
			t.Fatalf("joinPatterns(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
