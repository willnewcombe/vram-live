package startup

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

const (
	prefRunKey      = `Software\Microsoft\Windows\CurrentVersion\Run`
	prefSettingsKey = `Software\VRAMLive`
)

var (
	prefSystemDir = filepath.Join(os.Getenv("SystemRoot"), "System32")
	prefAdvapi    = syscall.NewLazyDLL(filepath.Join(prefSystemDir, "advapi32.dll"))
	prefDriveType = syscall.NewLazyDLL(filepath.Join(prefSystemDir, "kernel32.dll")).NewProc("GetDriveTypeW")
	prefCreate    = prefAdvapi.NewProc("RegCreateKeyExW")
	prefSet       = prefAdvapi.NewProc("RegSetValueExW")
	prefDelete    = prefAdvapi.NewProc("RegDeleteValueW")
)

// Load reads the existing preference without writing to the registry.
// Run is false if Windows started a stale or invalid sign-in entry.
func Load(login bool) (controller Controller, run bool) {
	path, err := startupLocation()
	return loadLogin(windowsLoginStore{}, path, err, login)
}

type windowsLoginStore struct{}

func fixedDrive(path string) bool {
	if !validProgram(path) {
		return false
	}
	dir, e := syscall.UTF16PtrFromString(path[:3])
	if e != nil {
		return false
	}
	kind, _, _ := prefDriveType.Call(uintptr(unsafe.Pointer(dir)))
	return kind == 3
}

func startupLocation() (string, error) {
	path, e := os.Executable()
	if e != nil || !filepath.IsAbs(path) || !validProgram(path) {
		return "", errTemporary
	}
	temp := []string{os.TempDir(), os.Getenv("TEMP"), os.Getenv("TMP")}
	for _, key := range []string{"SystemRoot", "LOCALAPPDATA"} {
		if base := os.Getenv(key); base != "" {
			temp = append(temp, filepath.Join(base, "Temp"))
		}
	}
	if e = signInPath(path, fixedDrive(path), temp...); e != nil {
		return path, e
	}
	// Check junctions and short paths without changing the registered path.
	resolved, e := filepath.EvalSymlinks(path)
	if e != nil || !filepath.IsAbs(resolved) {
		return path, errTemporary
	}
	return path, signInPath(resolved, fixedDrive(resolved), temp...)
}

// No key creation during reads or removal. No machine-wide writes or
// changes to Windows StartupApproved, policies, services or scheduled tasks.
func prefOpen(field string, write, create bool) (syscall.Handle, error) {
	key := prefRunKey
	if preferenceField(field) {
		key = prefSettingsKey
	} else if !knownSlot(field) {
		return 0, errSignConflict
	}
	path, _ := syscall.UTF16PtrFromString(key)
	var h syscall.Handle
	access := uint32(syscall.KEY_QUERY_VALUE)
	if write {
		access |= syscall.KEY_SET_VALUE
	}
	e := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, path, 0, access, &h)
	if e == syscall.ERROR_FILE_NOT_FOUND && write && create {
		rc, _, _ := prefCreate.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(path)), 0, 0, 0, uintptr(access), 0, uintptr(unsafe.Pointer(&h)), 0)
		if rc != 0 {
			return 0, errSettings
		}
		return h, nil
	}
	return h, e
}

func signString(h syscall.Handle, name *uint16) (string, error) {
	var words [260]uint16
	size := uint32(len(words) * 2)
	var kind uint32
	e := syscall.RegQueryValueEx(h, name, nil, &kind, (*byte)(unsafe.Pointer(&words[0])), &size)
	if e == syscall.ERROR_FILE_NOT_FOUND {
		return "", nil
	}
	if e != nil && e != syscall.ERROR_MORE_DATA {
		return "", errSettings
	}
	if e != nil || kind != syscall.REG_SZ || size%2 != 0 || size > uint32(len(words)*2) {
		return "", errSignConflict
	}
	return decodeSignString(words[:size/2])
}

func (windowsLoginStore) read(field string) (string, error) {
	h, e := prefOpen(field, false, false)
	if e == syscall.ERROR_FILE_NOT_FOUND {
		return "", nil
	}
	if e != nil {
		return "", errSettings
	}
	defer syscall.RegCloseKey(h)
	name, _ := syscall.UTF16PtrFromString(field)
	return signString(h, name)
}

func (windowsLoginStore) replace(field, expected, next string) error {
	if !preferenceField(field) && next != "" && !recognised(field, next) {
		return errSignConflict
	}
	h, e := prefOpen(field, true, expected == "" && next != "")
	if e != nil {
		return errSettings
	}
	defer syscall.RegCloseKey(h)
	name, _ := syscall.UTF16PtrFromString(field)
	current, e := signString(h, name)
	if e != nil || current != expected {
		return errChanged
	}
	if current == next {
		return nil
	}
	var rc uintptr
	if next == "" {
		rc, _, _ = prefDelete.Call(uintptr(h), uintptr(unsafe.Pointer(name)))
	} else {
		data, e := syscall.UTF16FromString(next)
		if e != nil || len(data) > 260 {
			return errSettings
		}
		rc, _, _ = prefSet.Call(uintptr(h), uintptr(unsafe.Pointer(name)), 0, syscall.REG_SZ, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)*2))
	}
	if rc != 0 {
		return errSettings
	}
	return nil
}

// Updates is a separate per-user preference. Neither operation reads or
// writes the Run key, even when this version has no sign-in support.
func ReadUpdates() (string, error) {
	return (windowsLoginStore{}).read(updatesField)
}

func SaveUpdates(expected, next string) error {
	return (windowsLoginStore{}).replace(updatesField, expected, next)
}

// ReadWake and SaveWake use a separate preference. Neither touches the
// sign-in command, update receipt or power settings.
func ReadWake() (string, error) {
	return (windowsLoginStore{}).read(wakeField)
}

func SaveWake(expected, next string) error {
	if next != "on" && next != "off" {
		return errSettings
	}
	return (windowsLoginStore{}).replace(wakeField, expected, next)
}
