//go:build linux && simulation

package updater

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Model Windows handle-based moves with ordinary files in a fresh directory.
// Neither the test executable nor an actual VRAM Live install is ever opened.
func simulatedInstall(t *testing.T) (installOps, string, image) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, Program)
	if err := os.WriteFile(path, []byte("old app"), 0600); err != nil {
		t.Fatal(err)
	}
	old, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	id, err := fingerprint(old)
	old.Close()
	if err != nil {
		t.Fatal(err)
	}
	paths := map[*os.File]string{}
	locked := false
	t.Cleanup(func() {
		if locked {
			t.Error("leaked directory lock")
		}
		for f := range paths {
			if _, err := f.Stat(); err == nil {
				t.Error("leaked file handle")
			}
		}
	})
	return installOps{
		lockDir: func(d string) (func(), error) {
			if locked || d != dir {
				t.Fatal("bad install lock")
			}
			locked = true
			return func() { locked = false }, nil
		},
		open: func(p string, create bool) (*os.File, error) {
			if !locked || filepath.Dir(p) != dir {
				t.Fatal("invalid open")
			}
			flags := os.O_RDONLY
			if create {
				if filepath.Ext(p) != ".tmp" {
					t.Fatal("stage must use a non-executable name")
				}
				flags = os.O_CREATE | os.O_EXCL | os.O_RDWR
			}
			f, err := os.OpenFile(p, flags, 0600)
			if err == nil {
				paths[f] = p
			}
			return f, err
		},
		mark: func(f *os.File) error {
			if !locked || filepath.Ext(paths[f]) != ".tmp" {
				t.Fatal("mark must precede publication")
			}
			return nil
		},
		move: func(f *os.File, to string) error {
			from := paths[f]
			if !locked || from == "" || filepath.Dir(to) != dir {
				t.Fatal("invalid rename")
			}
			if _, err := os.Lstat(to); !errors.Is(err, os.ErrNotExist) {
				return os.ErrExist
			}
			if err := os.Rename(from, to); err != nil {
				return err
			}
			paths[f] = to
			return nil
		},
		discard: func(f *os.File) {
			if !locked || filepath.Ext(paths[f]) != ".tmp" {
				t.Fatal("attempt to discard installed file")
			}
			if err := os.Remove(paths[f]); err != nil {
				t.Fatal(err)
			}
		},
	}, path, id
}

func checkInstallFiles(t *testing.T, path string, want []byte, count int) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatal("incorrect executable or data loss", err)
	}
	all, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(all) != count {
		t.Fatal("unexpected file count", all)
	}
}

func TestVerifiedInstallAndLaunchRollback(t *testing.T) {
	for _, name := range []string{"fresh", "backup exists", "new image quarantined"} {
		t.Run(name, func(t *testing.T) {
			ops, path, id := simulatedInstall(t)
			files := 1
			backup := filepath.Join(filepath.Dir(path), backupStem+".bak")
			if name == "backup exists" {
				if err := os.WriteFile(backup, []byte("unrelated"), 0600); err != nil {
					t.Fatal(err)
				}
				files++
			}
			data := syntheticPE()
			undo, err := ops.swap(path, id, syntheticRelease(data), data)
			if err != nil || undo == nil {
				t.Fatal("valid release rejected", err)
			}
			checkInstallFiles(t, path, data, files+1)
			if name == "new image quarantined" {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
			if err := undo(); err != nil {
				t.Fatal(err)
			}
			checkInstallFiles(t, path, []byte("old app"), files)
			if files == 2 {
				checkInstallFiles(t, backup, []byte("unrelated"), files)
			}
			if undo() == nil {
				t.Fatal("rollback must not work twice")
			}
		})
	}
}

func TestInstallFailurePreservesOriginal(t *testing.T) {
	for _, name := range []string{"unverified", "old tag", "different copy", "unwritable", "zone", "corrupt stage", "backup", "move"} {
		t.Run(name, func(t *testing.T) {
			ops, path, id := simulatedInstall(t)
			data := syntheticPE()
			r := syntheticRelease(data)
			switch name {
			case "unverified":
				data[8] ^= 32
			case "old tag":
				r.Tag = CurrentTag
			case "different copy":
				id.sum = hashOf([]byte("other app"))
			case "unwritable":
				ops.lockDir = func(string) (func(), error) { return nil, os.ErrPermission }
			case "zone":
				ops.mark = func(*os.File) error { return os.ErrPermission }
			case "corrupt stage":
				ops.mark = func(f *os.File) error { return f.Truncate(5) }
			case "backup":
				ops.move = func(*os.File, string) error { return os.ErrPermission }
			case "move":
				move := ops.move
				ops.move = func(f *os.File, dest string) error {
					if filepath.Ext(f.Name()) == ".tmp" {
						return os.ErrPermission
					}
					return move(f, dest)
				}
			}
			if undo, err := ops.swap(path, id, r, data); err == nil || undo != nil {
				t.Fatal("unsafe install accepted")
			}
			checkInstallFiles(t, path, []byte("old app"), 1)
		})
	}
}

func TestRollbackDoesNotMoveChangedFiles(t *testing.T) {
	for _, name := range []string{"new copy", "old data", "new data"} {
		t.Run(name, func(t *testing.T) {
			ops, path, id := simulatedInstall(t)
			data := syntheticPE()
			undo, err := ops.swap(path, id, syntheticRelease(data), data)
			if err != nil {
				t.Fatal(err)
			}
			want := data
			files := 2
			target := path
			replacement := []byte("changed")
			switch name {
			case "new copy":
				if err := os.Rename(path, path+".aside"); err != nil {
					t.Fatal(err)
				}
				files++
				replacement = data // Same bytes, different file identity.
			case "old data":
				target = filepath.Join(filepath.Dir(path), backupStem+".bak")
			case "new data":
				want = replacement
			}
			if err := os.WriteFile(target, replacement, 0600); err != nil {
				t.Fatal(err)
			}
			if !errors.Is(undo(), ErrRestore) {
				t.Fatal("rollback accepted a changed file")
			}
			checkInstallFiles(t, path, want, files)
			checkInstallFiles(t, target, replacement, files)
		})
	}
}

func TestOccupiedTargetKeepsBothFiles(t *testing.T) {
	ops, path, id := simulatedInstall(t)
	move := ops.move
	ops.move = func(f *os.File, to string) error {
		if filepath.Ext(f.Name()) == ".tmp" {
			if err := os.WriteFile(path, []byte("unexpected app"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		return move(f, to)
	}
	data := syntheticPE()
	if undo, err := ops.swap(path, id, syntheticRelease(data), data); !errors.Is(err, ErrRestore) || undo != nil {
		t.Fatal("expected manual recovery")
	}
	checkInstallFiles(t, path, []byte("unexpected app"), 2)
	checkInstallFiles(t, filepath.Join(filepath.Dir(path), backupStem+".bak"), []byte("old app"), 2)
}
