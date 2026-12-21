//go:build simulation

package worker

import (
	"os"
	"path/filepath"
	"testing"
)

// A ZIP reader can block a replacement on Windows. The primary logs remain
// mandatory, but a blocked export must not tear down a working experiment.
func TestLockedExport(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "session")
	for _, d := range []string{dir, dir + ".zip"} {
		must(os.Mkdir(d, 0700))
	}
	for _, name := range sessionFiles {
		must(os.WriteFile(filepath.Join(dir, name), []byte("ok"), 0600))
	}
	s := &test{dir: dir, live: true}
	s.pack()
	if !s.exportBlocked || s.caution {
		t.Fatal("incorrect export warning")
	}
	if _, err := os.Stat(dir + ".partial"); !os.IsNotExist(err) {
		t.Fatal("left partial ZIP")
	}
	must(os.Remove(dir + ".zip"))
	s.pack()
	if s.exportBlocked {
		t.Fatal("failed to recover ZIP export")
	}
	if st, err := os.Stat(dir + ".zip"); err != nil || st.Size() == 0 {
		t.Fatal(err)
	}
}
