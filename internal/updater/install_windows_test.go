//go:build windows && amd64

package updater

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const child = "VRAM_DISPOSABLE_INSTALL_TEST"

func TestWindowsRunningImage(t *testing.T) {
	if os.Getenv(child) == "child" {
		fmt.Fprintln(os.Stdout, "mapped")
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}
	data := syntheticPE()
	testWindowsSwap(t, syntheticRelease(data), data)
}

// Tag CI builds this test against each pinned historical updater, including its
// production Check and Download entry points. Only the test and expected
// manifest come from the new checkout. The downloaded app is never run.
func TestWindowsPublishedUpgrade(t *testing.T) {
	target := os.Getenv("VRAM_UPGRADE_TARGET")
	if target == "" {
		t.Skip("release workflow only")
	}
	manifest, err := os.ReadFile(filepath.Join("..", "..", "release", "vram-live.json"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := decodeManifest(manifest)
	if err != nil || CurrentTag != os.Getenv("VRAM_UPGRADE_FROM") || want.Tag != target || !newer(target, CurrentTag) {
		t.Fatal("wrong updater or release", CurrentTag, want.Tag, target, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	got, err := Check(ctx)
	if err != nil || got != want {
		t.Fatal("public update differs from the tagged release", got.Tag, err)
	}
	data, err := Download(ctx, got)
	if err != nil || !VerifyExecutable(got, data) {
		t.Fatal("download verification failed", err)
	}
	testWindowsSwap(t, got, data)
	t.Log("Installed and rolled back", CurrentTag, "to", got.Tag, len(data), "bytes", hashOf(data))
}

// Only a disposable copy of the Go test program ever executes. The child
// waits on a pipe while Windows keeps its original image mapped. The parent
// swaps in the test bytes, verifies the Internet zone and restores the child.
func testWindowsSwap(t *testing.T, release Release, newData []byte) {
	t.Helper()
	sandbox := t.TempDir()
	if permanentFolder(sandbox) {
		t.Fatal("production accepted a temp folder")
	}
	// Windows TEMP sometimes uses 8.3 names. Keep the real canonical path
	// checks active even for this scratch directory.
	folder, err := os.Open(sandbox)
	if err != nil {
		t.Fatal(err)
	}
	long := resolvedPath(syscall.Handle(folder.Fd()))
	folder.Close()
	dir, ok := strings.CutPrefix(long, `\\?\`)
	if !ok || !filepath.IsAbs(dir) || len(filepath.VolumeName(dir)) != 2 {
		t.Fatal("need a local NTFS sandbox")
	}
	path := filepath.Join(dir, Program)
	app, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(app)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	// Limit the test exception to this exact temp directory. Hosted CI
	// may run as an elevated user. All handle and rename rules still apply.
	ops := winOps
	ops.lockDir = func(base string) (func(), error) {
		if base != dir {
			t.Fatal("escaped test sandbox")
		}
		return pinFolders(dir)
	}
	unlock, err := ops.lockDir(dir)
	if err != nil {
		t.Fatal("pin sandbox", err)
	}
	unlock()
	ops.open = func(name string, create bool) (*os.File, error) {
		f, err := openImage(name, create)
		if err != nil {
			t.Log("open", filepath.Base(name), err)
		}
		return f, err
	}
	ops.mark = func(f *os.File) error {
		err := markDownload(f)
		if err != nil {
			t.Log("write Internet zone", err)
		}
		return err
	}
	ops.move = func(f *os.File, to string) error {
		err := renameImage(f, to)
		if err != nil {
			t.Log("rename to", filepath.Base(to), err)
		}
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "-test.run=^TestWindowsRunningImage$")
	cmd.Env = append(os.Environ(), child+"=child")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		in.Close()
		if err := cmd.Wait(); err != nil {
			t.Error("child exited unexpectedly", err)
		}
	}()
	if s, err := bufio.NewReader(out).ReadString('\n'); err != nil || strings.TrimSpace(s) != "mapped" {
		t.Fatal("child not ready", err)
	}

	current, err := openImage(path, false)
	if err != nil {
		t.Fatal("open mapped image", err)
	}
	old, err := fingerprint(current)
	current.Close()
	if err != nil || old.sum != hashOf(data) {
		t.Fatal("fingerprint", err)
	}

	undo, err := ops.swap(path, old, release, newData)
	if err != nil {
		t.Fatal("install", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, newData) {
		t.Fatal("wrong installed bytes", err)
	}
	zone, err := os.ReadFile(path + ":Zone.Identifier")
	if err != nil || string(zone) != "[ZoneTransfer]\r\nZoneId=3\r\n" {
		t.Fatal("missing Internet zone", err)
	}
	if err := undo(); err != nil {
		t.Fatal("rollback", err)
	}
	restored, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(restored, data) {
		t.Fatal("original was not restored", err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Error("unexpected files left behind", err)
	}
}
