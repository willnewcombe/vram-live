//go:build windows && amd64

package updater

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	updateKernel = syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", "kernel32.dll"))
	updateDrive  = updateKernel.NewProc("GetDriveTypeW")
	finalName    = updateKernel.NewProc("GetFinalPathNameByHandleW")
	setInfo      = updateKernel.NewProc("SetFileInformationByHandle")
	winOps       = installOps{lockFolders, openImage, markDownload, renameImage, discardStage}
)

// Take a snapshot the first time the tray checks eligibility. The worker
// never calls this. Recheck file identity and digest under lock at install.
var runningCopy = sync.OnceValues(func() (string, image) {
	path, err := os.Executable()
	if err != nil || !strings.EqualFold(filepath.Base(path), Program) {
		return "", image{}
	}
	unlock, err := lockFolders(filepath.Dir(path))
	if err != nil {
		return "", image{}
	}
	defer unlock()
	f, err := openRunningImage(path, time.Sleep)
	if err != nil {
		return "", image{}
	}
	defer f.Close()
	id, err := fingerprint(f)
	if err != nil {
		return "", image{}
	}
	return path, id
})

// The previous tray holds the replacement open without FILE_SHARE_DELETE
// until ShellExecute returns. Give it a moment to release that handle before
// caching the eligibility check. Install and rollback still fail immediately.
func openRunningImage(path string, wait func(time.Duration)) (*os.File, error) {
	const sharingViolation = syscall.Errno(32) // ERROR_SHARING_VIOLATION
	for retries := 0; ; retries++ {
		f, err := openImage(path, false)
		if err != sharingViolation || retries == 10 {
			return f, err
		}
		wait(50 * time.Millisecond)
	}
}

// CanInstall is a read-only preflight. Access can still change later.
func CanInstall() bool {
	path, _ := runningCopy()
	return path != ""
}

// Install is called only with a release freshly verified by Check, with
// no worker and exclusive ownership of the tray instance. If the caller
// immediately starts the new app and that launch fails, call rollback.
func Install(r Release, data []byte) (rollback func() error, err error) {
	path, original := runningCopy()
	if path == "" {
		return nil, errInstall
	}
	return winOps.swap(path, original, r, data)
}

func standardUser() bool {
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return false
	}
	defer token.Close()
	var elevated, n uint32
	return syscall.GetTokenInformation(token, syscall.TokenElevation, (*byte)(unsafe.Pointer(&elevated)), 4, &n) == nil &&
		n == 4 && elevated == 0
}

// Allow only ordinary drive-letter paths. Reject aliases to temporary
// folders as well as junctions or cloud placeholders along the path.
func permanentFolder(dir string) bool {
	if len(dir) < 4 || dir[1:3] != `:\` || !filepath.IsAbs(dir) || dir != filepath.Clean(dir) ||
		strings.ContainsAny(dir[3:], ":/") || len(utf16.Encode([]rune(dir))) > 190 {
		return false
	}
	root, err := syscall.UTF16PtrFromString(dir[:3])
	if err != nil {
		return false
	}
	kind, _, _ := updateDrive.Call(uintptr(unsafe.Pointer(root)))
	if kind != 3 { // DRIVE_FIXED
		return false
	}
	temps := []string{os.TempDir(), os.Getenv("TMP"), os.Getenv("TEMP")}
	for _, key := range []string{"LOCALAPPDATA", "SystemRoot"} {
		if base := os.Getenv(key); base != "" {
			temps = append(temps, filepath.Join(base, "Temp"))
		}
	}
	for _, temp := range temps {
		if temp == "" {
			continue
		}
		t := strings.TrimRight(filepath.Clean(temp), `\`)
		if len(dir) >= len(t) && strings.EqualFold(dir[:len(t)], t) && (len(dir) == len(t) || dir[len(t)] == '\\') {
			return false
		}
	}
	return true
}

func resolvedPath(h syscall.Handle) string {
	var buf [512]uint16
	n, _, _ := finalName.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0)
	if n == 0 || n >= uintptr(len(buf)) {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func canonical(h syscall.Handle, path string) bool {
	return strings.EqualFold(resolvedPath(h), `\\?\`+path)
}

// Keep each directory open without FILE_SHARE_DELETE, so no ancestor
// can be renamed out from under either operation in the swap.
func lockFolders(dir string) (func(), error) {
	if !standardUser() || !permanentFolder(dir) {
		return nil, errInstall
	}
	return pinFolders(dir)
}

func pinFolders(dir string) (func(), error) {
	var held []syscall.Handle
	unlock := func() {
		for _, h := range held {
			syscall.CloseHandle(h)
		}
	}
	path := dir[:3]
	for _, part := range strings.Split(dir[3:], `\`) {
		path = filepath.Join(path, part)
		p, err := syscall.UTF16PtrFromString(path)
		if err != nil {
			unlock()
			return nil, errInstall
		}
		access := uint32(0x80) // FILE_READ_ATTRIBUTES
		if path == dir {
			access |= 2 // FILE_ADD_FILE
		}
		h, err := syscall.CreateFile(p, access, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil,
			syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS|syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
		if err != nil {
			unlock()
			return nil, errInstall
		}
		held = append(held, h)
		var info syscall.ByHandleFileInformation
		if syscall.GetFileInformationByHandle(h, &info) != nil ||
			info.FileAttributes&(syscall.FILE_ATTRIBUTE_DIRECTORY|syscall.FILE_ATTRIBUTE_REPARSE_POINT) != syscall.FILE_ATTRIBUTE_DIRECTORY ||
			(path == dir && !canonical(h, dir)) {
			unlock()
			return nil, errInstall
		}
	}
	return unlock, nil
}

func openImage(path string, create bool) (*os.File, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, errInstall
	}
	access, disposition := uint32(syscall.GENERIC_READ|0x10000), uint32(syscall.OPEN_EXISTING) // DELETE permits handle-based rename
	if create {
		access |= syscall.GENERIC_WRITE
		disposition = syscall.CREATE_NEW
	}
	h, err := syscall.CreateFile(p, access, syscall.FILE_SHARE_READ, nil, disposition, syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	var info syscall.ByHandleFileInformation
	const blocked = syscall.FILE_ATTRIBUTE_REPARSE_POINT | syscall.FILE_ATTRIBUTE_DIRECTORY | syscall.FILE_ATTRIBUTE_READONLY
	if syscall.GetFileInformationByHandle(h, &info) != nil ||
		info.FileAttributes&blocked != 0 || info.NumberOfLinks != 1 || !canonical(h, path) {
		syscall.CloseHandle(h)
		return nil, errInstall
	}
	return os.NewFile(uintptr(h), path), nil
}

// Treat downloaded bytes as Internet content. Fail closed if the drive
// cannot store the Zone.Identifier stream. Renames stay on this volume.
func markDownload(f *os.File) error {
	p, err := syscall.UTF16PtrFromString(f.Name() + ":Zone.Identifier")
	if err != nil {
		return errInstall
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_WRITE, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil, syscall.CREATE_NEW, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return errInstall
	}
	zone := os.NewFile(uintptr(h), f.Name())
	const marker = "[ZoneTransfer]\r\nZoneId=3\r\n"
	n, err := zone.WriteString(marker)
	flushed := zone.Sync()
	if zone.Close() != nil || flushed != nil || err != nil || n != len(marker) {
		return errInstall
	}
	return nil
}

func renameImage(f *os.File, target string) error {
	name, err := syscall.UTF16FromString(target)
	if err != nil || len(name) > 260 {
		return errInstall
	}
	// FILE_RENAME_INFO on Windows x64. ReplaceIfExists and RootDirectory
	// are both zero. FileNameLength excludes the terminating NUL.
	var info struct {
		Replace, Root uintptr
		Bytes         uint32
		Name          [260]uint16
	}
	info.Bytes = uint32(len(name)-1) * 2
	copy(info.Name[:], name)
	ok, _, err := setInfo.Call(f.Fd(), 3, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info)) // FileRenameInfo
	if ok == 0 {
		return err
	}
	return nil
}

// Best-effort cleanup targets only the owned temporary handle. Never
// delete a pathname that another process could have occupied.
func discardStage(f *os.File) {
	remove := uint32(1)
	setInfo.Call(f.Fd(), 4, uintptr(unsafe.Pointer(&remove)), unsafe.Sizeof(remove)) // FileDispositionInfo
}
