//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	procOpenClipboard    = user32.NewProc("OpenClipboard")
	procCloseClipboard   = user32.NewProc("CloseClipboard")
	procEmptyClipboard   = user32.NewProc("EmptyClipboard")
	procSetClipboardData = user32.NewProc("SetClipboardData")
	procGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	procGlobalFree       = kernel32.NewProc("GlobalFree")
	procGlobalLock       = kernel32.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	procRtlMoveMemory    = kernel32.NewProc("RtlMoveMemory")
)

// copyText puts text on the clipboard. It returns false if another app is holding the
// clipboard or Windows refused.
func copyText(hwnd uintptr, text string) bool {
	u16, err := syscall.UTF16FromString(text)
	if err != nil {
		return false
	}
	if r, _, _ := procOpenClipboard.Call(hwnd); r == 0 {
		return false
	}
	defer procCloseClipboard.Call()
	if r, _, _ := procEmptyClipboard.Call(); r == 0 {
		return false
	}
	size := uintptr(len(u16) * 2)
	mem, _, _ := procGlobalAlloc.Call(0x0002, size) // GMEM_MOVEABLE
	if mem == 0 {
		return false
	}
	p, _, _ := procGlobalLock.Call(mem)
	if p == 0 {
		_, _, _ = procGlobalFree.Call(mem)
		return false
	}
	_, _, _ = procRtlMoveMemory.Call(p, uintptr(unsafe.Pointer(&u16[0])), size)
	_, _, _ = procGlobalUnlock.Call(mem)
	if r, _, _ := procSetClipboardData.Call(13, mem); r == 0 { // CF_UNICODETEXT
		_, _, _ = procGlobalFree.Call(mem)
		return false
	}
	return true // the clipboard owns the memory now
}
