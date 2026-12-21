//go:build windows && amd64

package updater

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestWindowsStartupSharingViolation(t *testing.T) {
	path := filepath.Join(t.TempDir(), Program)
	if err := os.WriteFile(path, []byte("disposable"), 0600); err != nil {
		t.Fatal(err)
	}
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	// Match the launcher's read-only handle, including its sharing mode.
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil,
		syscall.OPEN_EXISTING, syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		t.Fatal(err)
	}
	launcher := os.NewFile(uintptr(h), path)
	defer launcher.Close()
	path = strings.TrimPrefix(resolvedPath(h), `\\?\`)

	// A persistent conflict must stop retrying quickly.
	var total time.Duration
	f, err := openRunningImage(path, func(d time.Duration) {
		total += d
		if d <= 0 || total > 500*time.Millisecond {
			t.Fatal("startup retries exceeded budget", total)
		}
	})
	if f != nil || err != syscall.Errno(32) || total == 0 {
		t.Fatal("expected bounded sharing retries", err, total)
	}

	// Release the real handle during the retry, without a timing race.
	f, err = openRunningImage(path, func(time.Duration) {
		if err := launcher.Close(); err != nil {
			t.Fatal(err)
		}
	})
	if err != nil {
		t.Fatal("startup did not recover", err)
	}
	f.Close()

	_, err = openRunningImage(path+".missing", func(time.Duration) {
		t.Fatal("retried an unrelated failure")
	})
	if err != syscall.ERROR_FILE_NOT_FOUND {
		t.Fatal("missing file error", err)
	}
}
