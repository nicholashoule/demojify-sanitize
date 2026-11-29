// Oracle tests for the v1.3.0 single-pass Normalize and its zero-allocation
// isNormalized check: both must agree exactly with the multi-pass pipeline
// Normalize used through v1.2.0, kept here as legacyNormalize. Run beyond
// the seed corpus with, e.g.:
//
//	go test -run '^$' -fuzz FuzzNormalize -fuzztime 30s .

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
