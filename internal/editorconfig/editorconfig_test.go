// Tests for globs, parsing and the lookup through parent directories. The glob
// cases agree
// with the reference implementation (the Python "editorconfig" package), except
// that a backslash escapes "*", as the specification says.

package editorconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSectionGlob(t *testing.T) {
	tests := []struct {
		glob     string
		match    []string
		mismatch []string
	}{
		{"*", []string{"a", "a.md", "src/a.md", ".hidden"}, nil},
		{"*.md", []string{"a.md", ".md", "src/x/a.md"}, []string{"a.mdx", "md", "a.md/b"}},
		{"*.{yml,yaml}", []string{"a.yml", "x/a.yaml"}, []string{"a.yl", "a.{yml,yaml}"}},
		{"{*.go,go.mod,go.sum}", []string{"a.go", "x/go.mod", "go.sum"}, []string{"go.work"}},
		{"Makefile", []string{"Makefile", "sub/Makefile"}, []string{"makefile", "Makefile.am"}},
		{"tools/hook", []string{"tools/hook"}, []string{"hook", "a/tools/hook"}},
		{"/a.md", []string{"a.md"}, []string{"src/a.md"}},
		{"src/*", []string{"src/a"}, []string{"src/x/a", "src"}},
		{"src/**", []string{"src/a", "src/x/a"}, []string{"a"}},
		{"**/a.md", []string{"a.md", "x/y/a.md"}, []string{"b.md"}},
		{"a/**/b", []string{"a/b", "a/x/b", "a/x/y/b"}, []string{"ab", "a/xb"}},
		{"a?c", []string{"abc", "a\u00e9c"}, []string{"ac", "a/c", "abbc"}},
		{"[ab].c", []string{"a.c", "x/b.c"}, []string{"c.c"}},
		{"[!ab].c", []string{"c.c"}, []string{"a.c"}},
		{"[a-c]x", []string{"bx"}, []string{"dx", "-x"}},
		{"[a\\]]x", []string{"]x", "ax"}, []string{"\\x"}},
		{"{a{b,c},d}", []string{"ab", "ac", "d"}, []string{"a", "bd"}},
		{"a{,.b}", []string{"a", "a.b"}, []string{"ab"}},
		{"{single}", []string{"{single}"}, []string{"single"}},
		{"v{1..12}", []string{"v1", "v12"}, []string{"v0", "v13", "v01", "v"}},
		{"{-2..2}", []string{"-2", "0", "+1"}, []string{"-3", "3"}},
		{"\\*.md", []string{"*.md"}, []string{"a.md"}},
		{"{a,b", []string{"{a,b"}, []string{"a"}},
		{"[ab", []string{"[ab"}, []string{"a"}},
		{"[]", []string{"[]"}, []string{"a"}},
		{"[a/b]", nil, []string{"a", "b"}},
	}
	for _, tt := range tests {
		glob := parseSectionGlob(tt.glob)
		for _, name := range tt.match {
			if !globMatch(glob, []rune("/"+name)) {
				t.Errorf("[%s] does not match %s", tt.glob, name)
			}
		}
		for _, name := range tt.mismatch {
			if globMatch(glob, []rune("/"+name)) {
				t.Errorf("[%s] matches %s", tt.glob, name)
			}
		}
	}
}

// TestSectionGlobTime verifies that a glob made to backtrack takes time in
// proportion to its length.
func TestSectionGlobTime(t *testing.T) {
	start := time.Now()
	name := []rune("/" + strings.Repeat("a", 4000) + "b")
	for _, glob := range []string{
		strings.Repeat("*a", 500) + "c",
		strings.Repeat("**", 500) + "c",
		strings.Repeat("{a,aa}", 170),
		strings.Repeat("{", 500) + strings.Repeat("}", 500),
		strings.Repeat("{a,", 250) + strings.Repeat("}", 250),
		strings.Repeat("{", maxGlobBytes),
	} {
		if globMatch(parseSectionGlob(glob), name) {
			t.Errorf("[%.20s...] matches", glob)
		}
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("matching took %v", d)
	}
}

func FuzzSectionGlob(f *testing.F) {
	for _, s := range []string{"*.{a,b}", "[!a-", "{1..3}", "a/**/b", "\\", "{,}", "[\\", "{a\\"} {
		f.Add(s, "a/b")
	}
	f.Fuzz(func(_ *testing.T, glob, name string) {
		if len(glob) <= maxGlobBytes && len(name) <= 1000 {
			globMatch(parseSectionGlob(glob), []rune("/"+name))
		}
	})
}

func TestParseEditorConfig(t *testing.T) {
	cfg := parse("\ufeff# comment\r\nRoot = TRUE\r\n" +
		"[*]\r\nTrim_Trailing_Whitespace = True ; why\r\nend_of_line: LF # why\r\nindent_size = 2\r\nnonsense\r\n" +
		"[" + strings.Repeat("x", maxGlobBytes+1) + "]\nend_of_line = cr\n" +
		"[indent]\nindent_size = 2\n" +
		"[*.md] ; note\nroot = false\ninsert_final_newline = unset\n")
	if !cfg.root {
		t.Error("root = false, want true: the one in a section does not count")
	}
	if len(cfg.sections) != 2 {
		t.Fatalf("%d sections, want 2: those that set a property read here", len(cfg.sections))
	}
	want := []prop{{"trim_trailing_whitespace", "true"}, {"end_of_line", "lf"}}
	if got := cfg.sections[0].props; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("props = %v, want %v", got, want)
	}
}

func TestEditorConfigLookup(t *testing.T) {
	top := t.TempDir()
	write := func(path, content string) {
		t.Helper()
		path = filepath.Join(top, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
	}
	write(".editorconfig", "root = true\n[*]\nend_of_line = cr\n")
	write("repo/.editorconfig", "root = true\n[*]\nend_of_line = lf\ntrim_trailing_whitespace = true\n[*.md]\ntrim_trailing_whitespace = false\n[docs/*.txt]\ninsert_final_newline = true\n")
	write("repo/win/.editorconfig", "[*]\nend_of_line = crlf\n[keep/*]\nend_of_line = unset\n")
	write("big/.editorconfig", "root = true\n[*]\nend_of_line = lf\n"+strings.Repeat("# padding\n", maxFileBytes/10))
	if err := os.MkdirAll(filepath.Join(top, "dir", ".editorconfig"), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	files := New()
	for path, want := range map[string]Props{
		"a.go":              {EndOfLine: "cr"},
		"repo/a.go":         {TrimTrailingWhitespace: "true", EndOfLine: "lf"},
		"repo/x/a.md":       {TrimTrailingWhitespace: "false", EndOfLine: "lf"},
		"repo/docs/a.txt":   {TrimTrailingWhitespace: "true", EndOfLine: "lf", InsertFinalNewline: "true"},
		"repo/win/a.bat":    {TrimTrailingWhitespace: "true", EndOfLine: "crlf"},
		"repo/win/keep/a.c": {TrimTrailingWhitespace: "true"},
		"big/a.go":          {EndOfLine: "cr"}, // over the size limit: as if absent
		"dir/a.go":          {EndOfLine: "cr"}, // not a file: as if absent
	} {
		if got := files.Props(filepath.Join(top, filepath.FromSlash(path))); got != want {
			t.Errorf("%s: props = %+v, want %+v", path, got, want)
		}
	}
}
