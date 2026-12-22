//go:build windows

package main

import (
	"os"
	"syscall"
	"unsafe"
)

// exeOfWindow is the program file behind a window, or "" if Windows won't say.
func exeOfWindow(hwnd uintptr) string {
	var pid uint32
	_, _, _ = user32.NewProc("GetWindowThreadProcessId").Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	const limited = 0x1000 // PROCESS_QUERY_LIMITED_INFORMATION
	h, err := syscall.OpenProcess(limited, false, pid)
	if pid == 0 || err != nil {
		return ""
	}
	defer syscall.CloseHandle(h)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	ok, _, _ := kernel32.NewProc("QueryFullProcessImageNameW").Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if ok == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

// otherCopyRunning reports whether hwnd belongs to a different DropTrace than this one,
// such as an older version. Without saying so, opening a new version would only bring
// the old one's window back.
func otherCopyRunning(hwnd uintptr) bool {
	exe, err := os.Executable()
	return err == nil && differentCopy(exe, exeOfWindow(hwnd), isPackaged())
}

func sayOtherCopy() {
	const info, front = 0x40, 0x10000
	_, _, _ = procMessageBoxW.Call(0, uintptr(unsafe.Pointer(wstr(otherCopyText))), uintptr(unsafe.Pointer(wstr("DropTrace"))), info|front)
}
