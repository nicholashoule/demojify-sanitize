// Tests for ScanDirFunc (v1.3.0): it reports exactly the findings ScanDir
// returns, in the same order, one call per finding, and stops as
// filepath.WalkDir does.

package demojify_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	demojify "github.com/nicholashoule/demojify-sanitize"
)

// scanFuncTree writes a small tree: findings in the root and in two nested
// directories, clean files between them.
func scanFuncTree(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeTempDir(t, dir, "a")
	writeTempDir(t, dir, filepath.Join("a", "deep"))
	writeTempDir(t, dir, "b")
	writeTempFile(t, dir, "root.md", "root \u2705\n")
	writeTempFile(t, dir, "clean.md", "nothing here\n")
	writeTempFile(t, dir, filepath.Join("a", "one.md"), "one \U0001F680\n")
	writeTempFile(t, dir, filepath.Join("a", "two.md"), "two \U0001F680\n")
	writeTempFile(t, dir, filepath.Join("a", "deep", "three.md"), "three \u26A0\uFE0F\n")
	writeTempFile(t, dir, filepath.Join("b", "four.md"), "four \u274C\n")
	writeTempFile(t, dir, filepath.Join("b", "clean.md"), "clean\n")
	return dir
}

func TestScanDirFuncMatchesScanDir(t *testing.T) {
	cfg := demojify.SafeScanConfig()
	cfg.Root = scanFuncTree(t)
	cfg.CollectMatches = true
	want, err := demojify.ScanDir(cfg)
	if err != nil {
		t.Fatalf("ScanDir: %v", err)
	}
	if len(want) != 5 {
		t.Fatalf("ScanDir found %d files, want 5", len(want))
	}
	var got []demojify.Finding
	if err := demojify.ScanDirFunc(context.Background(), cfg, func(f demojify.Finding) error {
		got = append(got, f)
		return nil
	}); err != nil {
		t.Fatalf("ScanDirFunc: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ScanDirFunc findings differ from ScanDir:\n got %+v\nwant %+v", got, want)
	}
}

func TestScanDirFuncStops(t *testing.T) {
	cfg := demojify.SafeScanConfig()
	cfg.Root = scanFuncTree(t)
	stop := errors.New("stop")

	calls := 0
	err := demojify.ScanDirFunc(context.Background(), cfg, func(demojify.Finding) error {
		calls++
		return stop
	})
	if !errors.Is(err, stop) || calls != 1 {
		t.Errorf("error from fn: got err %v after %d calls, want %v after 1", err, calls, stop)
	}

	calls = 0
	err = demojify.ScanDirFunc(context.Background(), cfg, func(demojify.Finding) error {
		calls++
		return filepath.SkipAll
	})
	if err != nil || calls != 1 {
		t.Errorf("SkipAll: got err %v after %d calls, want nil after 1", err, calls)
	}

	// Walk order is lexical: a/deep/three.md, a/one.md, a/two.md, b/four.md,
	// root.md. SkipDir on a/one.md skips the rest of a/ (two.md), then the
	// walk continues into b/.
	var paths []string
	err = demojify.ScanDirFunc(context.Background(), cfg, func(f demojify.Finding) error {
		paths = append(paths, f.Path)
		if f.Path == "a/one.md" {
			return filepath.SkipDir
		}
		return nil
	})
	want := []string{"a/deep/three.md", "a/one.md", "b/four.md", "root.md"}
	if err != nil || !reflect.DeepEqual(paths, want) {
		t.Errorf("SkipDir: got %v, err %v; want %v, nil", paths, err, want)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls = 0
	err = demojify.ScanDirFunc(ctx, cfg, func(demojify.Finding) error {
		calls++
		return nil
	})
	if !errors.Is(err, context.Canceled) || calls != 0 {
		t.Errorf("canceled context: got err %v after %d calls, want context.Canceled after 0", err, calls)
	}
}
