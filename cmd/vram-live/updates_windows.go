//go:build windows && amd64

package main

import (
	"io"
	"os"
	"syscall"
	"unsafe"

	"github.com/willnewcombe/vram-live/internal/updater"
)

// Use the Windows shell's normal open operation, including any security
// prompts. Both the executable path and the optional argument originate
// in this process. No URL, arguments or commands come from the release.
func openUpdateLink(target string, login bool) bool {
	if target == "" {
		return false
	}
	var flags *uint16
	if login {
		flags = trayString("--login")
	}
	result, _, _ := trayDLL("shell32").NewProc("ShellExecuteW").Call(0,
		uintptr(unsafe.Pointer(trayString("open"))), uintptr(unsafe.Pointer(trayString(target))),
		uintptr(unsafe.Pointer(flags)), 0, 1)
	return int(result) > 32
}

// A previous Windows shutdown may have interrupted an update. During
// this single launch handoff, re-read the installed image under a handle
// that denies writes and renames, before asking the shell to open it.
func startReplacement(path string, r updater.Release, login bool) bool {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil,
		syscall.OPEN_EXISTING, syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return false
	}
	file := os.NewFile(uintptr(h), path)
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > updater.MaxExeSize {
		return false
	}
	data, err := io.ReadAll(io.LimitReader(file, updater.MaxExeSize+1))
	return err == nil && updater.VerifyExecutable(r, data) && openUpdateLink(path, login)
}
