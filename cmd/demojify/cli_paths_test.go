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
	for _, sub := range []string{"docs", "vendor", filepath.Join("vendor", "pkg")} {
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
	writeTempFile(t, filepath.Join(dir, "vendor", "pkg"), "p.md", "\u2705 vendored\n")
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
		{"skipped directory itself", []string{"vendor"}, 0, []string{"[PASS]"}, nil},
		{"directory in a skipped directory", []string{filepath.Join("vendor", "pkg")}, 0, []string{"[PASS]"}, nil},
		{"absolute skipped directory", []string{filepath.Join(dir, "vendor")}, 0, []string{"[PASS]"}, nil},
		{"-skip directory", []string{"-skip", "docs", "docs", "dirty.md"}, 1, []string{"[WARN] dirty.md"}, []string{"docs/a.md"}},
		{"-root reaches a skipped directory", []string{"-root", "vendor"}, 1, []string{"[WARN] v.md"}, nil},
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

	// A file reached by name, through its directory and by its absolute path
	// is one finding.
	stdout, _, _ := runCLI(t, filepath.Join("docs", "a.md"), "docs", filepath.Join(dir, "docs", "a.md"))
	if n := strings.Count(stdout, "[WARN]"); n != 1 {
		t.Errorf("%d findings for one file named twice, want 1: %s", n, stdout)
	}
}

// TestPathsOutsideWorkingDirectory covers paths that are not below the working
// directory: a skipped directory on the way to the file still counts (Git keeps
// a linked worktree's commit message in the main checkout's .git/), and one
// that holds the working directory does not.
func TestPathsOutsideWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	wd := filepath.Join(dir, "vendor", "app")
	gitDir := filepath.Join(dir, "main", ".git", "worktrees", "app")
	sibling := filepath.Join(dir, "vendor", "lib")
	for _, d := range []string{wd, gitDir, sibling} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
	}
	msg := writeTempFile(t, gitDir, "COMMIT_EDITMSG", "\u2705 message\n")
	lib := writeTempFile(t, sibling, "lib.md", "\u2705 lib\n")
	t.Chdir(wd)

	if stdout, stderr, code := runCLI(t, msg); code != 0 {
		t.Errorf("file in .git/: exit code = %d, want 0; stdout %q, stderr %q", code, stdout, stderr)
	}
	if stdout, stderr, code := runCLI(t, lib); code != 1 {
		t.Errorf("file beside the working directory: exit code = %d, want 1; stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestPathsFix(t *testing.T) {
	dir := t.TempDir()
	named := writeTempFile(t, dir, "named.md", "done \u2705\n")
	other := writeTempFile(t, dir, "other.md", "done \u2705\n")

	vendor := filepath.Join(dir, "vendor")
	if err := os.Mkdir(vendor, 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	vendored := writeTempFile(t, vendor, "v.md", "done \u2705\n")
	t.Chdir(dir)

	// Named twice, the file is still written once; vendor/ is left alone.
	if _, stderr, code := runCLI(t, "-fix", named, "named.md", "vendor"); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr %q", code, stderr)
	}
	for path, want := range map[string]string{named: "done\n", other: "done \u2705\n", vendored: "done \u2705\n"} {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if string(got) != want {
			t.Errorf("%s = %q, want %q", filepath.Base(path), got, want)
		}
	}
}

// TestPathsCompatibility covers commands whose extra arguments v1.3.0 ignored:
// they must not start to fail, rewrite files, or check less because of them.
func TestPathsCompatibility(t *testing.T) {
	const dirty = "done \u2705\n"
	tests := []struct {
		name     string
		args     []string
		wantCode int
		want     []string // files reported
		wantErr  string   // substring of stderr; "" means stderr is empty
	}{
		{"root and a path", []string{"-root", ".", "src"}, 1, []string{"a.md", "src/b.md"}, "-root is given"},
		{"root, a path and -quiet", []string{"-root", ".", "-quiet", "src"}, 1, nil, ""},
		{"flag after a path", []string{".", "-fix"}, 1, []string{"a.md", "src/b.md"}, "flags go before paths"},
		{"flag and value after a path", []string{".", "-exts", ".go"}, 1, []string{"a.md", "src/b.md"}, "flags go before paths"},
		{"go package pattern", []string{"./..."}, 1, []string{"a.md", "src/b.md"}, ""},
		{"go package pattern in a directory", []string{"src/..."}, 1, []string{"src/b.md"}, ""},
		{"file named like a flag", []string{"a.md", "-odd.md"}, 1, []string{"a.md", "-odd.md"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.Mkdir(filepath.Join(dir, "src"), 0o755); err != nil {
				t.Fatalf("Mkdir: %v", err)
			}
			file := writeTempFile(t, dir, "a.md", dirty)
			writeTempFile(t, filepath.Join(dir, "src"), "b.md", dirty)
			if strings.HasPrefix(tt.args[len(tt.args)-1], "-odd") {
				writeTempFile(t, dir, "-odd.md", dirty)
			}
			t.Chdir(dir)

			stdout, stderr, code := runCLI(t, tt.args...)
			if code != tt.wantCode || !strings.Contains(stderr, tt.wantErr) || (tt.wantErr == "" && stderr != "") {
				t.Errorf("exit code = %d, stderr = %q; want %d and %q", code, stderr, tt.wantCode, tt.wantErr)
			}
			if n := strings.Count(stdout, "[WARN]"); n != len(tt.want) {
				t.Errorf("%d files reported, want %d: %s", n, len(tt.want), stdout)
			}
			for _, name := range tt.want {
				if !strings.Contains(stdout, "[WARN] "+name+"\n") {
					t.Errorf("stdout = %q, want %s reported", stdout, name)
				}
			}
			if got, err := os.ReadFile(file); err != nil || string(got) != dirty {
				t.Errorf("a.md = %q, err = %v; want it unchanged", got, err)
			}
		})
	}
}

func TestPathsMisuse(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name     string
		args     []string
		wantCode int
		wantErr  string
	}{
		{"missing path", []string{filepath.Join(dir, "none.md")}, 1, "none.md"},
		{"flag after --", []string{"--", "-fix"}, 1, "-fix"},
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
