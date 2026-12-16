// CLI integration tests for path operands: files and directories instead of
// -root, the filters that still apply, -fix through a path, and misuse.

package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPaths(t *testing.T) {
	dir := t.TempDir()
	for _, sub := range []string{"docs", "vendor"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
	}
	writeTempFile(t, dir, "clean.md", "no emoji\n")
	writeTempFile(t, dir, "dirty.md", "\u2705 done\n")
	writeTempFile(t, dir, "my notes.md", "\u2705 spaced\n")
	writeTempFile(t, dir, "image.png", "\u2705 not an image\n")
	writeTempFile(t, filepath.Join(dir, "docs"), "a.md", "\u274c fail\n")
	writeTempFile(t, filepath.Join(dir, "vendor"), "v.md", "\u2705 vendored\n")
	t.Chdir(dir)

	tests := []struct {
		name     string
		args     []string
		wantCode int
		want     []string // substrings of stdout
		wantNot  []string
	}{
		{"clean file", []string{"clean.md"}, 0, []string{"[PASS] no findings"}, []string{"dirty.md"}},
		{"only the files named", []string{"clean.md", "dirty.md"}, 1, []string{"[WARN] dirty.md"}, []string{"docs/a.md"}},
		{"name with a space", []string{"my notes.md"}, 1, []string{"[WARN] my notes.md"}, nil},
		{"directory", []string{"docs"}, 1, []string{"[WARN] docs/a.md"}, []string{"dirty.md"}},
		{"absolute path", []string{filepath.Join(dir, "dirty.md")}, 1, []string{filepath.ToSlash(filepath.Join(dir, "dirty.md"))}, nil},
		{"skipped extension", []string{"image.png"}, 0, []string{"[PASS]"}, nil},
		{"skipped directory", []string{filepath.Join("vendor", "v.md")}, 0, []string{"[PASS]"}, nil},
		{"extension filter", []string{"-exts", ".txt", "dirty.md"}, 0, []string{"[PASS]"}, nil},
		{"after --", []string{"--", "dirty.md"}, 1, []string{"[WARN] dirty.md"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, code := runCLI(t, tt.args...)
			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d; stdout %q, stderr %q", code, tt.wantCode, stdout, stderr)
			}
			for _, s := range tt.want {
				if !strings.Contains(stdout, s) {
					t.Errorf("stdout = %q, want it to contain %q", stdout, s)
				}
			}
			for _, s := range tt.wantNot {
				if strings.Contains(stdout, s) {
					t.Errorf("stdout = %q, want no %q", stdout, s)
				}
			}
		})
	}

	// A file reached by name and through its directory is one finding.
	stdout, _, _ := runCLI(t, filepath.Join("docs", "a.md"), "docs")
	if n := strings.Count(stdout, "[WARN]"); n != 1 {
		t.Errorf("%d findings for one file named twice, want 1: %s", n, stdout)
	}
}

func TestPathsFix(t *testing.T) {
	dir := t.TempDir()
	named := writeTempFile(t, dir, "named.md", "done \u2705\n")
	other := writeTempFile(t, dir, "other.md", "done \u2705\n")

	if _, stderr, code := runCLI(t, "-fix", named); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr %q", code, stderr)
	}
	for path, want := range map[string]string{named: "done\n", other: "done \u2705\n"} {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if string(got) != want {
			t.Errorf("%s = %q, want %q", filepath.Base(path), got, want)
		}
	}
}

func TestPathsMisuse(t *testing.T) {
	dir := t.TempDir()
	file := writeTempFile(t, dir, "a.md", "no emoji\n")
	tests := []struct {
		name     string
		args     []string
		wantCode int
		wantErr  string
	}{
		{"root and paths", []string{"-root", dir, file}, 2, "not both"},
		{"missing path", []string{filepath.Join(dir, "none.md")}, 1, "none.md"},
		{"flag after a path", []string{file, "-fix"}, 1, "-fix"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, stderr, code := runCLI(t, tt.args...)
			if code != tt.wantCode || !strings.Contains(stderr, tt.wantErr) {
				t.Errorf("exit code = %d, stderr = %q; want %d and %q", code, stderr, tt.wantCode, tt.wantErr)
			}
		})
	}
}
