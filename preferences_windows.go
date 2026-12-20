package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const (
	prefRunKey = `Software\Microsoft\Windows\CurrentVersion\Run`
	prefName   = "VRAMLive31"
)

var (
	prefAdvapi   = syscall.NewLazyDLL("advapi32.dll")
	prefCreate   = prefAdvapi.NewProc("RegCreateKeyExW")
	prefSet      = prefAdvapi.NewProc("RegSetValueExW")
	prefDelete   = prefAdvapi.NewProc("RegDeleteValueW")
	prefMessage  = syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")
	prefConflict = errors.New("A different sign-in entry already uses VRAMLive31. It was left unchanged. If you moved the program, disable sign-in from the original copy first.")
)

func prefCommand() ([]uint16, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(exe) || strings.ContainsAny(exe, "\"\r\n") {
		return nil, errors.New("Cannot register this application path at sign-in.")
	}
	return syscall.UTF16FromString(`"` + exe + `" --login`)
}

// Never create a key during a status check or removal.
func prefOpen(write, create bool) (syscall.Handle, error) {
	var h syscall.Handle
	path, _ := syscall.UTF16PtrFromString(prefRunKey)
	access := uint32(syscall.KEY_QUERY_VALUE)
	if write {
		access |= syscall.KEY_SET_VALUE
	}
	err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, path, 0, access, &h)
	if err == syscall.ERROR_FILE_NOT_FOUND && write && create {
		rc, _, _ := prefCreate.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(path)),
			0, 0, 0, uintptr(access), 0, uintptr(unsafe.Pointer(&h)), 0)
		if rc != 0 {
			return 0, syscall.Errno(rc)
		}
		return h, nil
	}
	return h, err
}

// Treat a different path, arguments, registry type or malformed UTF-16 as a
// conflict. Compare all bytes, including the terminating NUL, before a write.
func prefOwned(h syscall.Handle, name *uint16, command []uint16) (bool, error) {
	var kind uint32
	got := make([]uint16, len(command))
	size := uint32(len(got) * 2)
	err := syscall.RegQueryValueEx(h, name, nil, &kind, (*byte)(unsafe.Pointer(&got[0])), &size)
	if err == syscall.ERROR_FILE_NOT_FOUND {
		return false, nil
	}
	if err == syscall.ERROR_MORE_DATA {
		return false, prefConflict
	}
	if err != nil {
		return false, err
	}
	if kind != syscall.REG_SZ || size != uint32(len(command)*2) {
		return false, prefConflict
	}
	for i := range got {
		if got[i] != command[i] {
			return false, prefConflict
		}
	}
	return true, nil
}

// Indicates registration for this executable. Windows can separately disable
// startup items. Do not alter Windows' StartupApproved or policy keys.
func startupEnabled() bool {
	command, err := prefCommand()
	if err != nil {
		return false
	}
	h, err := prefOpen(false, false)
	if err != nil {
		return false
	}
	defer syscall.RegCloseKey(h)
	name, _ := syscall.UTF16PtrFromString(prefName)
	owned, err := prefOwned(h, name, command)
	return err == nil && owned
}

// Registration is separate from Windows' own startup switches. Leave V3
// untouched. Manual startup remains available even with an old Run entry.
func prefV3Registered(h syscall.Handle) (bool, error) {
	name, _ := syscall.UTF16PtrFromString("VRAMLive3")
	var size uint32
	err := syscall.RegQueryValueEx(h, name, nil, nil, nil, &size)
	if err == syscall.ERROR_FILE_NOT_FOUND {
		return false, nil
	}
	return size > 2, err
}

// Called only in response to an explicit user toggle.
func setStartupEnabled(enable bool) error {
	command, err := prefCommand()
	if err != nil {
		return err
	}
	if enable && len(command) > 260 {
		return errors.New("The command is too long for Windows sign-in. Move the app to a shorter path first.")
	}
	h, err := prefOpen(true, enable)
	if !enable && err == syscall.ERROR_FILE_NOT_FOUND {
		return nil
	}
	if err != nil {
		return fmt.Errorf("Cannot open the current user's sign-in key: %w", err)
	}
	defer syscall.RegCloseKey(h)
	name, _ := syscall.UTF16PtrFromString(prefName)
	owned, err := prefOwned(h, name, command)
	if err != nil || owned == enable {
		return err
	}
	if enable {
		legacy, err := prefV3Registered(h)
		if err != nil {
			return fmt.Errorf("Cannot check V3 sign-in registration: %w", err)
		}
		if legacy {
			return errors.New("V3 still has a sign-in entry. Turn off sign-in in V3 before enabling it in 3.1. No entries changed.")
		}
	}
	var rc uintptr
	if enable {
		rc, _, _ = prefSet.Call(uintptr(h), uintptr(unsafe.Pointer(name)), 0, syscall.REG_SZ,
			uintptr(unsafe.Pointer(&command[0])), uintptr(2*len(command)))
	} else {
		rc, _, _ = prefDelete.Call(uintptr(h), uintptr(unsafe.Pointer(name)))
	}
	if rc != 0 {
		return fmt.Errorf("Cannot update the sign-in entry: %w", syscall.Errno(rc))
	}
	return nil
}

func prefDialog(title, text string, flags uintptr) uintptr {
	caption, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(title, "\x00", " "))
	body, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(text, "\x00", " "))
	result, _, _ := prefMessage.Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(caption)), flags)
	return result
}

func confirmV3() bool {
	message := "Save your work. Close games, OCCT and all other VRAM holders.\r\n\r\n" +
		"Protection is experimental. Memory errors and crashes remain possible. The hold uses up to 2 GiB plus driver overhead.\r\n\r\n" +
		"A fresh GPU scan runs after wake. Check the tray status before gaming. Exit releases the hold. Start at sign-in is optional.\r\n\r\n"
	if h, err := prefOpen(false, false); err == nil {
		legacy, err := prefV3Registered(h)
		syscall.RegCloseKey(h)
		if err == nil && legacy {
			message += "V3 still has a sign-in entry. Only one version can run at a time. Disable sign-in in V3 before enabling it in 3.1.\r\n\r\n"
		}
	}
	// MB_YESNO | MB_ICONWARNING | MB_DEFBUTTON2. Only IDYES accepts.
	return prefDialog("VRAM Live 3.1 beta", message+"Start the scan?", 0x04|0x30|0x100) == 6
}

func showV3(title, text string) {
	prefDialog(title, text, 0x40)
}
