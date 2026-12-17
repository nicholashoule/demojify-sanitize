// CLI integration tests for the audit, -fix, -sub, -normalize, -quiet, and
// -version modes: exit codes, status output, root validation, and idempotence.

package main_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCleanDirectoryExitZero(t *testing.T) {
	dir := t.TempDir()
	writeTempFile(t, dir, "clean.txt", "No emoji here\n")

	stdout, _, code := runCLI(t, "-root", dir)
	if code != 0 {
		t.Errorf("exit code = %d, want 0 for clean directory", code)
	}
	if !strings.Contains(stdout, "[PASS] no findings") {
		t.Errorf("stdout = %q, want [PASS] no findings", stdout)
	}
}

func TestEmojiFoundExitOne(t *testing.T) {
	dir := t.TempDir()
	writeTempFile(t, dir, "emoji.txt", "\u2705 build passed\n")

	stdout, _, code := runCLI(t, "-root", dir)
	if code != 1 {
		t.Errorf("exit code = %d, want 1 when emoji found (audit mode)", code)
	}
	if !strings.Contains(stdout, "[WARN]") {
		t.Errorf("stdout = %q, want [WARN] report", stdout)
	}
}

func TestFixStripsEmoji(t *testing.T) {
	dir := t.TempDir()
	path := writeTempFile(t, dir, "fix.txt", "\U0001F680 Deploy complete\n")

	stdout, _, code := runCLI(t, "-root", dir, "-fix")
	if code != 0 {
		t.Errorf("exit code = %d, want 0 after -fix", code)
	}
	if !strings.Contains(stdout, "[PASS]") {
		t.Errorf("stdout = %q, want [PASS] confirmation", stdout)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixed file: %v", err)
	}
	if strings.ContainsAny(string(data), "\U0001F680") {
		t.Errorf("file still contains emoji after -fix: %q", data)
	}
}

// TestFixKeepsScriptJoiners: the CLI uses the script-aware preset, so a
// joiner that shapes script text is neither reported nor removed, while the
// emoji beside it (and the joiners inside an emoji sequence) still go. -sub
// takes the substitution path, which must honor the preset too.
func TestFixKeepsScriptJoiners(t *testing.T) {
	const halfForm = "\u0915\u094d\u200d\u0937" // Devanagari ka + virama + ZWJ + ssa
	const persian = "\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645"

	clean := t.TempDir()
	writeTempFile(t, clean, "script.txt", halfForm+" "+persian+"\n")
	if stdout, _, code := runCLI(t, "-root", clean); code != 0 {
		t.Errorf("script joiners alone reported as findings (exit %d): %q", code, stdout)
	}

	// The fixer closes the gap a removed emoji leaves (its usual behavior).
	for _, tc := range []struct{ flag, want string }{
		{"-fix", halfForm + " ok family " + persian + "\n"},
		{"-sub", halfForm + " ok [APPROVED] family " + persian + "\n"},
	} {
		dir := t.TempDir()
		path := writeTempFile(t, dir, "mixed.txt", halfForm+" ok \U0001F44D family \U0001F468\u200d\U0001F469\u200d\U0001F467 "+persian+"\n")
		stdout, _, code := runCLI(t, "-root", dir, tc.flag)
		if code != 0 {
			t.Fatalf("%s: exit code = %d, want 0", tc.flag, code)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: read fixed file: %v", tc.flag, err)
		}
		if string(data) != tc.want {
			t.Errorf("%s result = %+q, want %+q", tc.flag, data, tc.want)
		}
		// Thumbs up, then the family's three people and two joiners; the
		// half-form's joiner is not an occurrence.
		if !strings.Contains(stdout, "fixed 6 occurrence(s)") {
			t.Errorf("%s output = %q, want 6 occurrences (the script joiner is not one)", tc.flag, stdout)
		}
	}
}

func TestSubSubstitutesEmoji(t *testing.T) {
	dir := t.TempDir()
	path := writeTempFile(t, dir, "sub.txt", "\u2705 tests passed\n")

	stdout, _, code := runCLI(t, "-root", dir, "-sub")
	if code != 0 {
		t.Errorf("exit code = %d, want 0 after -sub", code)
	}
	if !strings.Contains(stdout, "[PASS]") {
		t.Errorf("stdout = %q, want [PASS] confirmation", stdout)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read substituted file: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "[PASS]") {
		t.Errorf("file = %q, want checkmark replaced with [PASS]", content)
	}
}

func TestSubNormalize(t *testing.T) {
	dir := t.TempDir()
	path := writeTempFile(t, dir, "norm.txt", "\u2705 tests  passed\n\n\n\nDone.\n")

	_, _, code := runCLI(t, "-root", dir, "-sub", "-normalize")
	if code != 0 {
		t.Errorf("exit code = %d, want 0 after -sub -normalize", code)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	content := string(data)
	if strings.Contains(content, "\n\n\n") {
		t.Errorf("file still has triple newlines after -normalize: %q", content)
	}
	if strings.Contains(content, "  ") {
		t.Errorf("file still has double spaces after -normalize: %q", content)
	}
}

// TestNormalizeKeepsLineEnds verifies that -normalize rewrites a file only for
// its spacing, keeping the final newline and CRLF line endings.
func TestNormalizeKeepsLineEnds(t *testing.T) {
	dir := t.TempDir()
	files := []struct{ name, content, want string }{
		{"clean.md", "clean\n", "clean\n"},
		{"clean.bat", "@echo off\r\n", "@echo off\r\n"},
		{"spaces.md", "two  spaces \n\n\n\nend\n\n", "two spaces\n\nend\n"},
		{"spaces.bat", "echo  hi\r\n", "echo hi\r\n"},
	}
	for _, f := range files {
		writeTempFile(t, dir, f.name, f.content)
	}
	stdout, stderr, code := runCLI(t, "-root", dir, "-normalize")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr %q", code, stderr)
	}
	if n := strings.Count(stdout, "[WARN]"); n != 2 || strings.Contains(stdout, "clean.") {
		t.Errorf("%d files reported, want only the 2 with spacing to fix: %s", n, stdout)
	}
	for _, f := range files {
		if got, err := os.ReadFile(filepath.Join(dir, f.name)); err != nil || string(got) != f.want {
			t.Errorf("%s = %q, err = %v; want %q", f.name, got, err, f.want)
		}
	}
}

// TestEditorConfig verifies that the CLI follows an .editorconfig, also one
// above the path named, and that an audit does not depend on it.
func TestEditorConfig(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "docs"), 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	writeTempFile(t, dir, ".editorconfig", "root = true\n[*]\ntrim_trailing_whitespace = false\ninsert_final_newline = true\n")
	path := writeTempFile(t, filepath.Join(dir, "docs"), "a.txt", "a \u2705 \nb ")
	writeTempFile(t, filepath.Join(dir, "docs"), "clean.txt", "a \nb ")
	t.Chdir(dir)

	stdout, _, code := runCLI(t, "docs")
	if code != 1 || strings.Contains(stdout, "clean.txt") {
		t.Errorf("audit: exit code = %d, stdout = %q; want 1 and only a.txt", code, stdout)
	}
	for _, step := range []struct{ flag, want string }{{"-fix", "a \nb "}, {"-normalize", "a \nb \n"}} {
		if _, stderr, code := runCLI(t, step.flag, "docs"); code != 0 {
			t.Fatalf("%s: exit code = %d, stderr = %q", step.flag, code, stderr)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != step.want {
			t.Errorf("after %s: a.txt = %q, err = %v; want %q", step.flag, got, err, step.want)
		}
	}
}

func TestQuietSuppressesOutput(t *testing.T) {
	dir := t.TempDir()
	writeTempFile(t, dir, "emoji.txt", "\u2705 done\n")

	stdout, _, code := runCLI(t, "-root", dir, "-quiet")
	if code != 1 {
		t.Errorf("exit code = %d, want 1 (audit mode, emoji found)", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty with -quiet", stdout)
	}
}

func TestQuietFixSuppressesOutput(t *testing.T) {
	dir := t.TempDir()
	writeTempFile(t, dir, "emoji.txt", "\u2705 done\n")

	stdout, _, code := runCLI(t, "-root", dir, "-fix", "-quiet")
	if code != 0 {
		t.Errorf("exit code = %d, want 0 after -fix -quiet", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty with -quiet", stdout)
	}
}

func TestBadRootExitsNonZero(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-such-dir", "deep")
	_, stderr, code := runCLI(t, "-root", missing)
	if code == 0 {
		t.Error("exit code = 0, want non-zero for missing root")
	}
	if !strings.Contains(stderr, "root directory") {
		t.Errorf("stderr = %q, want 'root directory' error", stderr)
	}
}

func TestRootNotDirectoryExitsNonZero(t *testing.T) {
	dir := t.TempDir()
	path := writeTempFile(t, dir, "file.txt", "not a dir\n")

	_, stderr, code := runCLI(t, "-root", path)
	if code == 0 {
		t.Error("exit code = 0, want non-zero when root is a file")
	}
	if !strings.Contains(stderr, "not a directory") {
		t.Errorf("stderr = %q, want 'not a directory' error", stderr)
	}
}

func TestFixIdempotent(t *testing.T) {
	dir := t.TempDir()
	path := writeTempFile(t, dir, "idem.txt", "\U0001F680 rocket\n")

	// First fix
	_, _, code := runCLI(t, "-root", dir, "-fix")
	if code != 0 {
		t.Fatalf("first -fix exit code = %d, want 0", code)
	}

	data1, _ := os.ReadFile(path)

	// Second run should find nothing
	stdout, _, code := runCLI(t, "-root", dir)
	if code != 0 {
		t.Errorf("second audit exit code = %d, want 0 (already clean)", code)
	}
	if !strings.Contains(stdout, "[PASS]") {
		t.Errorf("stdout = %q, want [PASS] after fix", stdout)
	}

	data2, _ := os.ReadFile(path)
	if !bytes.Equal(data1, data2) {
		t.Errorf("file changed between runs: %q -> %q", data1, data2)
	}
}

func TestVersionFlag(t *testing.T) {
	stdout, stderr, code := runCLI(t, "-version")
	if code != 0 {
		t.Errorf("exit code = %d, want 0 for -version", code)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty for -version", stderr)
	}
	if !strings.HasPrefix(stdout, "demojify ") {
		t.Fatalf("stdout = %q, want output beginning with \"demojify \"", stdout)
	}
	// Version token must be non-empty and either a semver tag or "(devel)".
	token := strings.TrimSpace(strings.TrimPrefix(stdout, "demojify "))
	if token == "" {
		t.Error("version token is empty")
	}
	isSemver := strings.HasPrefix(token, "v") && strings.Contains(token, ".")
	isDevel := strings.HasPrefix(token, "(devel)")
	if !isSemver && !isDevel {
		t.Errorf("version token %q is neither a semver tag nor \"(devel)\"", token)
	}
	// Output must end with a newline (fmt.Println guarantee).
	if !strings.HasSuffix(stdout, "\n") {
		t.Errorf("stdout = %q, want trailing newline", stdout)
	}
}

// TestVersionFlagNoScan verifies that -version exits immediately without
// performing a directory scan, even when -root points to a directory that
// contains emoji.
func TestVersionFlagNoScan(t *testing.T) {
	dir := t.TempDir()
	writeTempFile(t, dir, "emoji.txt", "\u2705 check\n")

	stdout, _, code := runCLI(t, "-version", "-root", dir)
	if code != 0 {
		t.Errorf("exit code = %d, want 0 for -version", code)
	}
	if strings.Contains(stdout, "[WARN]") || strings.Contains(stdout, "[PASS]") {
		t.Errorf("stdout = %q, want no scan output when -version is set", stdout)
	}
}

// TestNestedFilePathForwardSlash verifies that [WARN] output always contains
// forward-slash separators regardless of the host OS. ScanDir normalises paths
// with filepath.ToSlash so Windows callers get "sub/file.txt" rather than
// "sub\file.txt".
