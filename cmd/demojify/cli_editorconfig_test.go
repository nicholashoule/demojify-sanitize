// CLI integration tests for .editorconfig: what each setting does to a rewritten
// file, and that a file it does not rewrite is left alone.

package main_test

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEditorConfigSettings(t *testing.T) {
	const config = "root = true\n[*]\nend_of_line = lf\ninsert_final_newline = true\ntrim_trailing_whitespace = true\n"
	const keepMarkdown = "[*.md]\ntrim_trailing_whitespace = false\n[*.bat]\nend_of_line = crlf\n"
	files := map[string]string{
		"emoji.md":  "a \u2705  \r\nkept \r\nb",
		"emoji.txt": "a \u2705  \nuntouched  \nb",
		"clean.md":  "a  \nb",
		"clean.txt": "a  \r\nb",
		"run.bat":   "echo  hi\n",
	}
	tests := []struct {
		name, config, flag string
		want               map[string]string // files that change
	}{
		{"none, -fix", "", "-fix", map[string]string{
			"emoji.md":  "a  \r\nkept \r\nb",
			"emoji.txt": "a\nuntouched  \nb",
		}},
		{"-fix changes only lines that held emoji", config + keepMarkdown, "-fix", map[string]string{
			"emoji.md":  "a  \r\nkept \r\nb",
			"emoji.txt": "a\nuntouched  \nb",
		}},
		{"Markdown trimmed when asked", config, "-fix", map[string]string{
			"emoji.md":  "a\r\nkept \r\nb",
			"emoji.txt": "a\nuntouched  \nb",
		}},
		{"none, -normalize", "", "-normalize", map[string]string{
			"emoji.md":  "a  \r\nkept\r\nb",
			"emoji.txt": "a\nuntouched\nb",
			"clean.txt": "a\r\nb",
			"run.bat":   "echo hi\n",
		}},
		{"-normalize", config + keepMarkdown, "-normalize", map[string]string{
			"emoji.md":  "a  \nkept \nb\n",
			"emoji.txt": "a\nuntouched\nb\n",
			"clean.md":  "a  \nb\n",
			"clean.txt": "a\nb\n",
			"run.bat":   "echo hi\r\n",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			config := tt.config
			if config == "" {
				config = "root = true\n" // none above the test directory applies
			}
			writeTempFile(t, dir, ".editorconfig", config)
			for name, content := range files {
				writeTempFile(t, dir, name, content)
			}
			if _, stderr, code := runCLI(t, "-root", dir, tt.flag); code != 0 {
				t.Fatalf("exit code = %d, stderr = %q", code, stderr)
			}
			for name, content := range files {
				want, ok := tt.want[name]
				if !ok {
					want = content
				}
				if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(got) != want {
					t.Errorf("%s = %q, err = %v; want %q", name, got, err, want)
				}
			}
		})
	}
}
