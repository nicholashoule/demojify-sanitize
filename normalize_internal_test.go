// Oracle tests for the v1.3.0 single-pass Normalize and its zero-allocation
// isNormalized check: both must agree exactly with the multi-pass pipeline
// Normalize used through v1.2.0, kept here as legacyNormalize. Run beyond
// the seed corpus with, e.g.:
//
//	go test -run '^$' -fuzz '^FuzzNormalize$' -fuzztime 30s .

package demojify

import (
	"regexp"
	"strings"
	"testing"
)

var (
	legacyTrailingSpaceRE = regexp.MustCompile(`[ \t]+\n`)
	legacyMultiNewlineRE  = regexp.MustCompile(`\n{3,}`)
)

// legacyNormalize is Normalize as it stood before v1.3.0.
func legacyNormalize(text string) string {
	text = crlfReplacer.Replace(text)
	text = collapseInlineSpaces(text)
	text = legacyTrailingSpaceRE.ReplaceAllString(text, "\n")
	text = legacyMultiNewlineRE.ReplaceAllString(text, "\n\n")
	return strings.TrimSpace(text)
}

// normalizeCases stress each rule and their interplay: CR forms, tabs and
// space runs before and after the first non-space byte, whitespace-only
// lines, runs of line feeds, and Unicode spaces that only the final trim
// removes.
var normalizeCases = []string{
	"",
	" ",
	"\n\n\n",
	"a",
	"a\n",
	"a\r",
	"a\r\r\nb",
	"a\r\n\r\n\r\n\r\nb",
	"a\n\n\nb",
	"a\n \n\t\n\nb",
	"a \n",
	"a\t\nb",
	"  indented  text\twith\t\truns  \n",
	"\t\tcode\t// comment",
	"x\v \ny",
	"x \v\n y",
	"a  \u00A0",
	"\u00A0  a",
	"\u3000lead and trail\u3000",
	"line one\n\n\n\n  line two  \n\n",
	"no change needed\n\nsecond paragraph",
	"a\n\n",
	"\r",
	" \r\n \r\n",
	"tab\tinside",
	"two  spaces",
	"\xff \xfe  \xfd",
}

func TestNormalizeMatchesLegacy(t *testing.T) {
	for _, s := range append(normalizeCases, fuzzSeeds...) {
		checkNormalize(t, s)
	}
}

func FuzzNormalize(f *testing.F) {
	for _, s := range append(normalizeCases, fuzzSeeds...) {
		f.Add(s)
	}
	f.Fuzz(checkNormalize)
}

func checkNormalize(t *testing.T, s string) {
	t.Helper()
	want := legacyNormalize(s)
	if got := Normalize(s); got != want {
		t.Fatalf("Normalize(%q) = %q, legacy %q", s, got, want)
	}
	if got := isNormalized(s); got != (want == s) {
		t.Fatalf("isNormalized(%q) = %v, but legacy Normalize changes it: %v", s, got, want != s)
	}
	if got := isNormalizedBytes([]byte(s)); got != (want == s) {
		t.Fatalf("isNormalizedBytes(%q) = %v, want %v", s, got, want == s)
	}
}

func TestNormalizeFile(t *testing.T) {
	tests := []struct {
		name, original, cleaned, want string
	}{
		{"clean", "a\nb\n", "a\nb\n", "a\nb\n"},
		{"clean CRLF", "a\r\nb\r\n", "a\r\nb\r\n", "a\r\nb\r\n"},
		{"no final newline is added", "a\nb", "a\nb", "a\nb"},
		{"no final newline is added to CRLF", "a\r\nb", "a\r\nb", "a\r\nb"},
		{"blank lines at the end become one newline", "a\n\n\n", "a\n\n\n", "a\n"},
		{"blank lines in CRLF", "a\r\n\r\n\r\n\r\nb\r\n\r\n", "a\r\n\r\n\r\n\r\nb\r\n\r\n", "a\r\n\r\nb\r\n"},
		{"last line of spaces", "a\n  \t", "a\n  \t", "a\n"},
		{"last line was an emoji", "a\n\u2705", "a\n", "a\n"},
		{"spaces and trailing space", "a  b \n", "a  b \n", "a b\n"},
		{"mixed line endings become LF", "a\r\nb\nc\r\n", "a\r\nb\nc\r\n", "a\nb\nc\n"},
		{"bare CR becomes LF", "a\rb\r", "a\rb\r", "a\nb\n"},
		{"empty", "", "", ""},
		{"only newlines", "\n\n", "\n\n", ""},
		{"only CRLF", "\r\n", "\r\n", ""},
		{"only an emoji", "\u2705\n", "\n", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeFile(tt.original, tt.cleaned, fileStyle{}); got != tt.want {
				t.Errorf("normalizeFile(%q, %q) = %q, want %q", tt.original, tt.cleaned, got, tt.want)
			}
		})
	}
}

func TestNormalizeFileCleanDoesNotAllocate(t *testing.T) {
	text := strings.Repeat("a clean line\n", 100)
	if n := testing.AllocsPerRun(100, func() { _ = normalizeFile(text, text, fileStyle{}) }); n != 0 {
		t.Errorf("normalizeFile of a clean file: %v allocations, want 0", n)
	}
}

// FuzzNormalizeFile checks that normalizeFile differs from Normalize only in
// line breaks, and that a second run changes nothing.
func FuzzNormalizeFile(f *testing.F) {
	for _, s := range []string{"", "a\n", "a\r\nb\r\n", "a\r\nb\n", "a \n \t", "\n\n", "  a\n\n\n\nb", "\r", "a\u0085\n", "a\n\v\n"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		got := normalizeFile(s, s, fileStyle{})
		if n := Normalize(s); Normalize(got) != n {
			t.Errorf("normalizeFile(%q) = %q, which is not %q but for line breaks", s, got, n)
		}
		if again := normalizeFile(got, got, fileStyle{}); again != got {
			t.Errorf("normalizeFile is not idempotent on %q: %q, then %q", s, got, again)
		}
		if isCRLF(s) && got != "" && strings.Contains(got, "\n") && !isCRLF(got) {
			t.Errorf("normalizeFile(%q) = %q lost its CRLF line endings", s, got)
		}
	})
}
