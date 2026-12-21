package updater

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var (
	errInstall = errors.New("Cannot update this copy. Try a fresh ZIP in a writable local folder.")
	// ErrRestore means the caller must avoid launching the target path.
	ErrRestore = errors.New("Could not restore the previous version. Check the .bak file in the app folder.")
)

// Installed images are identified by handle identity as well as their contents.
// Neither rollback nor installation accepts a path from the feed, a settings
// file or command-line input. All production moves use non-replacing renames
// of the specific open handle, under locks on every parent directory.
type image struct {
	file os.FileInfo
	sum  string
}

func fingerprint(f *os.File) (image, error) {
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() || fi.Size() < 1 || fi.Size() > MaxExeSize {
		return image{}, errInstall
	}
	h := sha256.New()
	n, err := io.Copy(h, io.NewSectionReader(f, 0, fi.Size()))
	if err != nil || n != fi.Size() {
		return image{}, errInstall
	}
	return image{fi, hex.EncodeToString(h.Sum(nil))}, nil
}

func (i image) matches(f *os.File) bool {
	now, err := fingerprint(f)
	return err == nil && i.file != nil && i.sum == now.sum && os.SameFile(i.file, now.file)
}

type installOps struct {
	lockDir func(path string) (unlock func(), err error)
	open    func(path string, create bool) (*os.File, error)
	mark    func(f *os.File) error
	move    func(f *os.File, target string) error
	discard func(f *os.File)
}

const backupStem = "VRAM-Live.previous-" + CurrentTag

func (s installOps) swap(path string, original image, r Release, data []byte) (func() error, error) {
	if !strings.EqualFold(filepath.Base(path), Program) || !VerifyExecutable(r, data) {
		return nil, errIntegrity
	}
	dir := filepath.Dir(path)
	unlock, err := s.lockDir(dir)
	if err != nil {
		return nil, errInstall
	}
	defer unlock()
	old, err := s.open(path, false)
	if err != nil {
		return nil, errInstall
	}
	defer old.Close()
	if !original.matches(old) {
		return nil, errInstall
	}

	var nonce [12]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, errInstall
	}
	suffix := hex.EncodeToString(nonce[:])
	temp := filepath.Join(dir, "VRAM-Live."+suffix+".tmp")
	next, err := s.open(temp, true)
	if err != nil {
		return nil, errInstall
	}
	defer next.Close()
	moved := false
	defer func() {
		if !moved {
			s.discard(next)
		}
	}()
	if n, err := next.Write(data); err != nil || n != len(data) || next.Sync() != nil || s.mark(next) != nil {
		return nil, errInstall
	}
	staged, err := fingerprint(next)
	if err != nil || staged.sum != r.ExeSHA256 {
		return nil, errIntegrity
	}

	// Keep the old executable as a recovery copy. Never rotate or overwrite
	// another file, even when the user has installed this build before.
	backup := filepath.Join(dir, backupStem+".bak")
	if err = s.move(old, backup); errors.Is(err, os.ErrExist) {
		backup = filepath.Join(dir, backupStem+"-"+suffix+".bak")
		err = s.move(old, backup)
	}
	if err != nil {
		return nil, errInstall
	}
	if err = s.move(next, path); err != nil {
		if s.move(old, path) != nil {
			return nil, ErrRestore
		}
		return nil, errInstall
	}
	moved = true
	return func() error {
		return s.restore(path, backup, temp, original, staged)
	}, nil
}

// Restore is for an immediate failure to start the newly installed image.
// A missing executable can occur if security software quarantined it. Never
// move anything else out of the way to recreate the original path.
func (s installOps) restore(path, backup, temp string, original, staged image) error {
	unlock, err := s.lockDir(filepath.Dir(path))
	if err != nil {
		return ErrRestore
	}
	defer unlock()
	prev, err := s.open(backup, false)
	if err != nil {
		return ErrRestore
	}
	defer prev.Close()
	if !original.matches(prev) {
		return ErrRestore
	}
	current, err := s.open(path, false)
	if errors.Is(err, os.ErrNotExist) {
		if s.move(prev, path) != nil {
			return ErrRestore
		}
		return nil
	}
	if err != nil {
		return ErrRestore
	}
	defer current.Close()
	if !staged.matches(current) || s.move(current, temp) != nil {
		return ErrRestore
	}
	if s.move(prev, path) != nil {
		// If the path became occupied this move also refuses to replace it.
		_ = s.move(current, path)
		return ErrRestore
	}
	s.discard(current)
	return nil
}
