package main

import (
	"bytes"
	"strings"
	"testing"
)

// TestDriverRuns runs the driver end to end, so it fails to build or to run
// whenever the API it demonstrates changes.
func TestDriverRuns(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out); err != nil {
		t.Fatalf("run: %v\n%s", err, out.String())
	}
	s := out.String()
	if !strings.HasSuffix(s, "[PASS] driver completed successfully\n") {
		t.Errorf("output does not end with the PASS line:\n%s", s)
	}
	for i := range len(s) {
		if s[i] >= 0x80 {
			t.Fatalf("output holds a non-ASCII byte at %d; print emoji as escapes:\n%s", i, s)
		}
	}
	// The results the steps exist to show.
	for _, want := range []string{
		"ContainsEmojiWith(safe)=false",
		"WriteFinding after an edit: ErrFileChanged=true",
		"SanitizeFile: changed=true, re-run changed=false",
		"clean buffer returned as is (no copy): true",
		"ScanDirFunc + WriteFinding: fixed 2 file(s)",
		"ScanDirContext after the fix: 0 finding(s)",
		"FixDir: fixed=1 clean=2",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("output lacks %q:\n%s", want, s)
		}
	}
}
