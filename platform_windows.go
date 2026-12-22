//go:build windows

package main

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

// Load system DLLs by full path so a planted DLL beside the .exe can't be used.
func systemDLL(name string) *syscall.LazyDLL {
	buf := make([]uint16, 260)
	k32 := syscall.NewLazyDLL("kernel32.dll")
	n, _, _ := k32.NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.NewLazyDLL(syscall.UTF16ToString(buf[:n]) + `\` + name)
}

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	iphlpapi = systemDLL("iphlpapi.dll")
	dnsapi   = systemDLL("dnsapi.dll")
	user32   = systemDLL("user32.dll")
	shell32  = systemDLL("shell32.dll")
	gdi32    = systemDLL("gdi32.dll")
	gdiplus  = systemDLL("gdiplus.dll")
	advapi32 = systemDLL("advapi32.dll")
	comctl32 = systemDLL("comctl32.dll")
	comdlg32 = systemDLL("comdlg32.dll")
	uxtheme  = systemDLL("uxtheme.dll")
	dwmapi   = systemDLL("dwmapi.dll")

	procCreateMutexW     = kernel32.NewProc("CreateMutexW")
	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")

	procGetBestRoute         = iphlpapi.NewProc("GetBestRoute")
	procGetIfEntry2          = iphlpapi.NewProc("GetIfEntry2")
	procIcmpCreateFile       = iphlpapi.NewProc("IcmpCreateFile")
	procIcmpCloseHandle      = iphlpapi.NewProc("IcmpCloseHandle")
	procIcmpSendEcho         = iphlpapi.NewProc("IcmpSendEcho")
	procSHGetKnownFolderPath = systemDLL("shell32.dll").NewProc("SHGetKnownFolderPath")
	procCoTaskMemFree        = systemDLL("ole32.dll").NewProc("CoTaskMemFree")

	procDnsQueryW         = dnsapi.NewProc("DnsQuery_W")
	procDnsRecordListFree = dnsapi.NewProc("DnsRecordListFree")

	procRegSetValueExW  = advapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW = advapi32.NewProc("RegDeleteValueW")
	procMessageBoxW     = user32.NewProc("MessageBoxW")
	procShellExecuteW   = shell32.NewProc("ShellExecuteW")
)

// oldDataDir is where versions named Dropline kept their history.
func oldDataDir() string {
	if os.Getenv("DROPTRACE_DATA") != "" {
		return ""
	}
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		return filepath.Join(d, "Dropline")
	}
	return ""
}

// olderVersionRunning looks for a copy still running under the old name, so two
// copies can't log to the same history while it's being moved.
func olderVersionRunning() bool {
	for _, class := range []string{"DroplineMainWindow", "DroplineTrayWindow"} {
		name, _ := syscall.UTF16PtrFromString(class)
		if h, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(name)), 0); h != 0 {
			return true
		}
	}
	return false
}

var (
	procGetCurrentPackageFullName = kernel32.NewProc("GetCurrentPackageFullName")
	packagedOnce                  sync.Once
	packaged                      bool
)

// isPackaged reports whether this copy was installed from an MSIX package, such as
// through the Microsoft Store.
func isPackaged() bool {
	packagedOnce.Do(func() {
		if packagedTestMode {
			packaged = true
			return
		}
		var length uint32
		r, _, _ := procGetCurrentPackageFullName.Call(uintptr(unsafe.Pointer(&length)), 0)
		packaged = r != 15700 // APPMODEL_ERROR_NO_PACKAGE
	})
	return packaged
}

// startedBySignIn reports whether Windows launched the package's startup copy, which
// exists because a package's startup task can't pass --background.
func startedBySignIn() bool {
	exe, err := os.Executable()
	return err == nil && strings.EqualFold(filepath.Base(exe), startupExeName)
}

const startupExeName = "DropTraceStartup.exe"

// dataDir is where history is kept. A Store install uses its package's own LocalState
// folder: Windows redirects a package's writes under %LOCALAPPDATA% into a private copy
// unless the file already exists in the real folder, so the old shared folder could read
// history from one place and save it to another.
func dataDir() string {
	if d := os.Getenv("DROPTRACE_DATA"); d != "" {
		return d
	}
	if d := packageLocalState(); d != "" {
		return d
	}
	return legacyDataDir()
}

// legacyDataDir is the folder every version before 0.3.10 used, packaged or not.
func legacyDataDir() string {
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		return filepath.Join(d, "DropTrace")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "DropTrace")
}

var procGetCurrentPackageFamilyName = kernel32.NewProc("GetCurrentPackageFamilyName")

// packageLocalState returns %LOCALAPPDATA%\Packages\<family name>\LocalState for a Store
// install (the folder ApplicationData.LocalFolder points at), or "" when unpackaged.
func packageLocalState() string {
	if packagedTestMode || !isPackaged() {
		return ""
	}
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return ""
	}
	n := uint32(0)
	r, _, _ := procGetCurrentPackageFamilyName.Call(uintptr(unsafe.Pointer(&n)), 0)
	if r != 122 || n == 0 { // ERROR_INSUFFICIENT_BUFFER is the expected answer here
		return ""
	}
	buf := make([]uint16, n)
	if r, _, _ := procGetCurrentPackageFamilyName.Call(uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0]))); r != 0 {
		return ""
	}
	name := syscall.UTF16ToString(buf)
	if name == "" {
		return ""
	}
	return filepath.Join(local, "Packages", name, "LocalState")
}

var procMoveFileExW = kernel32.NewProc("MoveFileExW")

// replaceFile is the fallback when os.Rename can't replace a file, for example when
// Windows has put the two files in different places. It may copy instead of renaming.
func replaceFile(from, to string) error {
	f, err := syscall.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	t, err := syscall.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	const flags = 0x1 | 0x2 | 0x8 // MOVEFILE_REPLACE_EXISTING | MOVEFILE_COPY_ALLOWED | MOVEFILE_WRITE_THROUGH
	if r, _, err := procMoveFileExW.Call(uintptr(unsafe.Pointer(f)), uintptr(unsafe.Pointer(t)), flags); r == 0 {
		return err
	}
	return nil
}

var instanceMutex uintptr // held for the life of the process

func acquireSingleInstance() bool {
	name, _ := syscall.UTF16PtrFromString(`Local\DropTraceSingleInstance`)
	h, _, err := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if errors.Is(err, syscall.ERROR_ALREADY_EXISTS) {
		// Let go, or this copy's own handle would keep the lock alive after the other
		// copy closes, and retrying could never succeed.
		if h != 0 {
			_ = syscall.CloseHandle(syscall.Handle(h))
		}
		return false
	}
	instanceMutex = h
	return true
}

// dialogStartDir is where file dialogs first open. Without it they can fall back to the
// working folder, which is System32 when Windows starts the app at sign-in. Windows still
// reopens the folder the person last used after this first time.
func dialogStartDir() string {
	folderDocuments := syscall.GUID{Data1: 0xFDD39AD0, Data2: 0x238F, Data3: 0x46AF, Data4: [8]byte{0xAD, 0xB4, 0x6C, 0x85, 0x48, 0x03, 0x69, 0xC7}}
	var path *uint16
	if r, _, _ := procSHGetKnownFolderPath.Call(uintptr(unsafe.Pointer(&folderDocuments)), 0, 0, uintptr(unsafe.Pointer(&path))); r == 0 && path != nil {
		defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(path)))
		if dir := syscall.UTF16ToString(unsafe.Slice(path, 1024)[:wcslen(path)]); dir != "" {
			return dir
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	return dataDir()
}

func wcslen(p *uint16) int {
	n := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(p), n*2)) != 0 && n < 1024 {
		n++
	}
	return n
}

func fatal(msg string) {
	text, _ := syscall.UTF16PtrFromString(msg)
	title, _ := syscall.UTF16PtrFromString("DropTrace")
	_, _, _ = procMessageBoxW.Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), 0x10)
	os.Exit(1)
}

// showExistingInstance brings up the window of the copy that's already running. If that's
// another copy, such as an older version, it says so instead. quiet is for a start at
// sign-in, when nobody asked for a window.
func showExistingInstance(quiet bool) {
	class, _ := syscall.UTF16PtrFromString(windowClassName)
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(class)), 0)
	if hwnd == 0 {
		fatal("An older version of DropTrace is still running. Right-click its tray icon, choose Exit, and then open this version again.")
	}
	if otherCopyRunning(hwnd) {
		if !quiet {
			sayOtherCopy()
		}
		return
	}
	_, _, _ = procPostMessageW.Call(hwnd, wmShowApp, 0, 0)
}

func shellOpen(url string) {
	verb, _ := syscall.UTF16PtrFromString("open")
	target, _ := syscall.UTF16PtrFromString(url)
	_, _, _ = procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, 1)
}

// ---- Start with Windows ----

const (
	runKeyPath  = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue    = "DropTrace"
	keySetValue = 0x0002
	keyQuery    = 0x0001
	regSZ       = 1
)

func openRunKey(access uint32) (syscall.Handle, error) {
	var k syscall.Handle
	path, _ := syscall.UTF16PtrFromString(runKeyPath)
	err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, path, 0, access, &k)
	return k, err
}

func autostartEnabled() bool {
	if isPackaged() {
		return false
	}
	k, err := openRunKey(keyQuery)
	if err != nil {
		return false
	}
	defer syscall.RegCloseKey(k)
	name, _ := syscall.UTF16PtrFromString(runValue)
	var size uint32
	return syscall.RegQueryValueEx(k, name, nil, nil, nil, &size) == nil
}

func setAutostart(on bool) error {
	k, err := openRunKey(keySetValue)
	if err != nil {
		return err
	}
	defer syscall.RegCloseKey(k)
	name, _ := syscall.UTF16PtrFromString(runValue)
	if !on {
		r, _, _ := procRegDeleteValueW.Call(uintptr(k), uintptr(unsafe.Pointer(name)))
		if r != 0 && syscall.Errno(r) != syscall.ERROR_FILE_NOT_FOUND {
			return syscall.Errno(r)
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	value, _ := syscall.UTF16FromString(`"` + exe + `" --background`)
	r, _, _ := procRegSetValueExW.Call(uintptr(k), uintptr(unsafe.Pointer(name)), 0, regSZ,
		uintptr(unsafe.Pointer(&value[0])), uintptr(len(value)*2))
	if r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

// refreshAutostartPath keeps startup working if the .exe was moved.
func refreshAutostartPath() {
	if isPackaged() { // Windows manages a package's startup task
		return
	}
	// Keep the setting from the old name, then remove the old startup entry.
	if k, err := openRunKey(keyQuery | keySetValue); err == nil {
		old, _ := syscall.UTF16PtrFromString("Dropline")
		var size uint32
		hadOld := syscall.RegQueryValueEx(k, old, nil, nil, nil, &size) == nil
		if hadOld {
			_, _, _ = procRegDeleteValueW.Call(uintptr(k), uintptr(unsafe.Pointer(old)))
		}
		_ = syscall.RegCloseKey(k)
		if hadOld {
			if err := setAutostart(true); err != nil {
				log.Printf("couldn't move startup entry: %v", err)
			}
			return
		}
	}
	if autostartEnabled() {
		if err := setAutostart(true); err != nil {
			log.Printf("couldn't refresh startup entry: %v", err)
		}
	}
}
