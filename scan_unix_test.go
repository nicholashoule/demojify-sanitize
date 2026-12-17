//go:build unix

// Tests for ScanDir on file types only Unix has in a directory: a named pipe
// and a link to a device.

package demojify_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	demojify "github.com/nicholashoule/demojify-sanitize"
)

// TestScanDirSkipsPipesAndDevices verifies that a named pipe, which blocks
// whoever opens it, and a link to a device are skipped.
func TestScanDirSkipsPipesAndDevices(t *testing.T) {
	root := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(root, "a-pipe"), 0o600); err != nil {
		t.Skipf("cannot create a named pipe here: %v", err)
	}
	if err := os.Symlink("/dev/zero", filepath.Join(root, "b-device")); err != nil {
		t.Fatalf("Symlink: %v", err)
	}
	writeTempFile(t, root, "z.md", "\u2705 last\n")

	cfg := demojify.DefaultScanConfig()
	cfg.Root = root
	cfg.MaxFileBytes = 0

	type result struct {
		findings []demojify.Finding
		err      error
	}
	done := make(chan result, 1)
	go func() {
		findings, err := demojify.ScanDir(cfg)
		done <- result{findings, err}
	}()
	select {
	case r := <-done:
		if r.err != nil || len(r.findings) != 1 || r.findings[0].Path != "z.md" {
			t.Errorf("findings = %+v, err = %v; want only z.md", r.findings, r.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("ScanDir blocked on a named pipe or a device")
	}
}
