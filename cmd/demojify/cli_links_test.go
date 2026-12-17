// CLI integration tests for -fix on symbolic links: the link stays a link, its
// target is written once, and a target outside the directory scanned is not.

package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// symlink creates link to target, or skips the test where Windows denies it.
func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create a symlink here: %v", err)
	}
}

func TestFixLinks(t *testing.T) {
	const dirty, fixed = "done \u2705\n", "done\n"
	tests := []struct {
		name     string
		link     string // made in tree/, sorts before or after a.md
		target   string
		args     []string
		wantCode int
		wantErr  string
		want     map[string]string // content by path, after the run
	}{
		{"link before its target", "0.md", "a.md", []string{"-root", "tree"}, 0, "",
			map[string]string{"tree/a.md": fixed}},
		{"link after its target", "z.md", "a.md", []string{"-root", "tree"}, 0, "",
			map[string]string{"tree/a.md": fixed}},
		{"target outside -root", "0.md", "../out.md", []string{"-root", "tree"}, 1, "outside",
			map[string]string{"tree/a.md": fixed, "out.md": dirty}},
		{"target outside the directory named", "0.md", "../out.md", []string{"tree"}, 1, "outside",
			map[string]string{"tree/a.md": fixed, "out.md": dirty}},
		{"link named, target in the working directory", "0.md", "../out.md", []string{"tree/0.md"}, 0, "",
			map[string]string{"tree/a.md": dirty, "out.md": fixed}},
		{"link named, target outside the working directory", "0.md", "../../far.md", []string{"tree/0.md"}, 1, "outside",
			map[string]string{"../far.md": dirty}},
		{"link and target named", "0.md", "a.md", []string{"tree/0.md", "tree/a.md"}, 0, "",
			map[string]string{"tree/a.md": fixed}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			top := t.TempDir()
			wd := filepath.Join(top, "wd")
			if err := os.MkdirAll(filepath.Join(wd, "tree"), 0o755); err != nil {
				t.Fatalf("MkdirAll: %v", err)
			}
			writeTempFile(t, top, "far.md", dirty)
			writeTempFile(t, wd, "out.md", dirty)
			writeTempFile(t, filepath.Join(wd, "tree"), "a.md", dirty)
			link := filepath.Join(wd, "tree", tt.link)
			symlink(t, filepath.FromSlash(tt.target), link)
			t.Chdir(wd)

			stdout, stderr, code := runCLI(t, append([]string{"-fix"}, tt.args...)...)
			if code != tt.wantCode || !strings.Contains(stderr, tt.wantErr) {
				t.Errorf("exit code = %d, stderr = %q; want %d and %q; stdout %q", code, stderr, tt.wantCode, tt.wantErr, stdout)
			}
			if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
				t.Errorf("link is no longer a link: %v, %v", info, err)
			}
			for path, want := range tt.want {
				if got, err := os.ReadFile(filepath.FromSlash(path)); err != nil || string(got) != want {
					t.Errorf("%s = %q, err = %v; want %q", path, got, err, want)
				}
			}
		})
	}
}
