//go:build windows && amd64

package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/willnewcombe/vram-live/internal/updater"
)

// Exercise the real Windows shell and the exact path, version, hash and
// arguments used by the restart handoff. Only this locally compiled helper
// runs. It writes one marker in a temporary folder and never starts CUDA.
func TestWindowsUpdateRestart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "App with spaces")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	src, path := filepath.Join(dir, "probe.go"), filepath.Join(dir, updater.Program)
	const probe = `package main
import ("os"; "path/filepath")
func main() {
	exe, err := os.Executable()
	if err != nil || len(os.Args) != 1 { os.Exit(2) }
	if err := os.WriteFile(filepath.Join(filepath.Dir(exe), "started"), []byte(exe), 0600); err != nil { os.Exit(3) }
}`
	if err := os.WriteFile(src, []byte(probe), 0600); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-trimpath", "-ldflags=-H=windowsgui", "-o", path, src)
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build disposable Windows app: %v %s", err, output)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	r := updater.Release{Tag: "v99.1.0-beta.1", ZipSHA256: strings.Repeat("a", 64), ExeSHA256: fmt.Sprintf("%x", sha256.Sum256(data))}
	if !updater.VerifyExecutable(r, data) {
		t.Fatal("invalid local test image")
	}
	var restored bool
	undo := func() error { restored = true; return nil }
	u := appUpdates{release: r}
	u.release.ExeSHA256 = strings.Repeat("1", 64)
	if err := u.reopen(path, false, undo, startReplacement); err == nil || !restored {
		t.Fatal("changed image did not trigger rollback")
	}
	restored = false
	u.release = r
	if err := u.reopen(path, false, undo, startReplacement); err != nil || restored {
		t.Fatal("verified handoff", err)
	}
	expected, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(12 * time.Second)
	for time.Now().Before(until) {
		got, err := os.ReadFile(filepath.Join(dir, "started"))
		if err != nil || len(got) == 0 {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		if actual, e := os.Stat(string(got)); e == nil && os.SameFile(actual, expected) {
			t.Log("Verified Windows relaunch at the same path without sign-in arguments")
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("new program did not acknowledge launch")
}
