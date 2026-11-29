// Tests for the lookup structures derived from emojiRE in v1.3.0
// (emojiTable, emojiLead), the scans built on them (findEmoji, indexEmoji,
// indexEmojiBytes, emojiLen), and the table-driven removal, counting and
// FindAll. emojiRE stays the oracle: every check compares against the
// regexp itself, or against the pre-v1.3.0 regexp-based removal kept here,
// so an edit to its ranges cannot leave the fast paths behind. Run beyond
// the seed corpus with, e.g.:
//
//	go test -run '^$' -fuzz FuzzRemoveEmoji -fuzztime 30s .

package demojify

import (
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// anchoredEmojiLen is the pre-v1.3.0 per-position check: the length of an
// emojiRE match that starts at s[0], found by searching all of s.
func anchoredEmojiLen(s string) int {
	if loc := emojiRE.FindStringIndex(s); len(loc) > 0 && loc[0] == 0 {
		return loc[1]
	}
	return 0
}

// regexIndex is the start of emojiRE's leftmost match in s, or -1.
func regexIndex(s string) int {
	if loc := emojiRE.FindStringIndex(s); loc != nil {
		return loc[0]
	}
	return -1
}

// TestEmojiTableMatchesRegex checks every codepoint: isEmojiRune agrees with
// emojiRE on the rune alone, emojiLead marks its first byte, and emojiLen
// measures it.
func TestEmojiTableMatchesRegex(t *testing.T) {
	matched := 0
	for r := rune(0); r <= utf8.MaxRune; r++ {
		s := string(r) // a surrogate encodes as U+FFFD, which is not emoji
		want := emojiRE.MatchString(s)
		if got := isEmojiRune(r); got != want && utf8.ValidRune(r) {
			t.Fatalf("isEmojiRune(U+%04X) = %v, emojiRE says %v", r, got, want)
		}
		if !want {
			if n := emojiLen(s + "x"); n != 0 {
				t.Fatalf("emojiLen(U+%04X x) = %d, want 0", r, n)
			}
			continue
		}
		matched++
		if !emojiLead[s[0]] {
			t.Fatalf("emojiLead[%#x] unset for U+%04X", s[0], r)
		}
		if n := emojiLen(s + "x"); n != len(s) {
			t.Fatalf("emojiLen(U+%04X x) = %d, want %d", r, n, len(s))
		}
	}
	if matched == 0 {
		t.Fatal("emojiRE matched no codepoint")
	}
}

// TestEmojiLeadBytes pins the lead bytes: no ASCII, continuation or
// two-byte lead byte may be marked, or the byte scan could stop inside a
// rune the regexp decodes whole.
func TestEmojiLeadBytes(t *testing.T) {
	for b := range 256 {
		if emojiLead[b] && b < 0xE0 {
			t.Errorf("emojiLead[%#x] set; only three- and four-byte leads may be", b)
		}
	}
}

// indexCases are inputs where a byte scan and the regexp could disagree:
// invalid and truncated UTF-8, overlong forms, surrogates, stray
// continuation bytes, and text around emoji lead bytes that are not emoji.
var indexCases = []string{
	"",
	"plain ASCII",
	"\u2014 em dash, \u201Ccurly\u201D quotes\u2026",
	"\u4E2D\u6587 then \u2705",
	"\xE2",
	"\xE2\x9C",
	"\xE2\x9C\x85",
	"\xE2\x9C\x85\x85",
	"\xF0\x9F\x9A",
	"\xF0\x9F\x9A\U0001F680",
	"\xF0\x9F\x9A\x80",
	"\xE0\x80\x80\u2705",
	"\xED\xA0\x80\u2705",
	"\x80\x8D\u200D",
	"\xFF\xFE\u20E3",
	"\xF3\xA0\x80\xA0",
	"\xF4\x90\x80\x80\u2600",
	"a\u0300\u200D",
}

// TestIndexEmojiMatchesRegex compares both scans with emojiRE.
func TestIndexEmojiMatchesRegex(t *testing.T) {
	for _, s := range append(indexCases, fuzzSeeds...) {
		checkIndex(t, s)
	}
}

// FuzzIndexEmoji: on arbitrary bytes the scans, emojiLen at every offset,
// and Demojify, ContainsEmoji and CountEmoji agree with emojiRE.
func FuzzIndexEmoji(f *testing.F) {
	for _, s := range append(indexCases, fuzzSeeds...) {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		checkIndex(t, s)
		for i := range len(s) {
			if got, want := emojiLen(s[i:]), anchoredEmojiLen(s[i:]); got != want {
				t.Fatalf("emojiLen(%q[%d:]) = %d, anchored regexp %d", s, i, got, want)
			}
		}
		if got, want := Demojify(s), emojiRE.ReplaceAllString(s, ""); got != want {
			t.Fatalf("Demojify(%q) = %q, regexp %q", s, got, want)
		}
		if got, want := CountEmoji(s), len(emojiRE.FindAllString(s, -1)); got != want {
			t.Fatalf("CountEmoji(%q) = %d, regexp %d", s, got, want)
		}
	})
}

func checkIndex(t *testing.T, s string) {
	t.Helper()
	want := regexIndex(s)
	if got := indexEmoji(s); got != want {
		t.Fatalf("indexEmoji(%q) = %d, regexp %d", s, got, want)
	}
	if got := indexEmojiBytes([]byte(s)); got != want {
		t.Fatalf("indexEmojiBytes(%q) = %d, regexp %d", s, got, want)
	}
	if got := ContainsEmoji(s); got != (want >= 0) {
		t.Fatalf("ContainsEmoji(%q) = %v, regexp %v", s, got, want >= 0)
	}
}

// regexRemoveEmoji is the removal step of Sanitize as it stood before
// v1.3.0, built on emojiRE's own matching: the oracle for the table-driven
// removal in every mode.
func regexRemoveEmoji(text string, opts Options) string {
	switch {
	case opts.ScriptAware:
		return regexProtected(text, opts.AllowedRanges, allowedSpans(text, opts.AllowedEmojis), true)
	case len(opts.AllowedEmojis) > 0:
		return regexProtected(text, opts.AllowedRanges, allowedSpans(text, opts.AllowedEmojis), false)
	case len(opts.AllowedRanges) > 0:
		return emojiRE.ReplaceAllStringFunc(text, func(s string) string {
			if r, _ := utf8.DecodeRuneInString(s); unicode.IsOneOf(opts.AllowedRanges, r) {
				return s
			}
			return ""
		})
	default:
		return emojiRE.ReplaceAllString(text, "")
	}
}

// regexProtected is the pre-v1.3.0 demojifyProtected (scriptAware false)
// and demojifyScriptAware (true).
func regexProtected(text string, allowed []*unicode.RangeTable, protected []bool, scriptAware bool) string {
	locs := emojiRE.FindAllStringIndex(text, -1)
	var b strings.Builder
	last := 0
	for _, l := range locs {
		if l[0] < len(protected) && protected[l[0]] {
			continue
		}
		r, _ := utf8.DecodeRuneInString(text[l[0]:l[1]])
		if len(allowed) > 0 && unicode.IsOneOf(allowed, r) {
			continue
		}
		if scriptAware && keepInScript(text, l[0], l[1], r) {
			continue
		}
		b.WriteString(text[last:l[0]])
		last = l[1]
	}
	b.WriteString(text[last:])
	return b.String()
}

// regexFindAll is the pre-v1.3.0 FindAll.
func regexFindAll(text string) []string {
	seen := map[string]bool{}
	var out []string
	for _, seq := range emojiRE.FindAllString(text, -1) {
		if !seen[seq] {
			seen[seq] = true
			out = append(out, seq)
		}
	}
	return out
}

// removalOptions are the option sets whose removal paths differ.
var removalOptions = []Options{
	{RemoveEmojis: true},
	{RemoveEmojis: true, AllowedRanges: TechnicalSymbolRanges()},
	{RemoveEmojis: true, AllowedEmojis: []string{"\U0001F680", "\u2764\uFE0F", "1\uFE0F\u20E3"}},
	{RemoveEmojis: true, AllowedEmojis: []string{"\U0001F680"}, AllowedRanges: TechnicalSymbolRanges()},
	{RemoveEmojis: true, ScriptAware: true},
	{RemoveEmojis: true, ScriptAware: true, AllowedEmojis: []string{"\u2764\uFE0F"}, AllowedRanges: TechnicalSymbolRanges()},
}

// TestRemovalMatchesRegex runs the seeds through every removal path.
func TestRemovalMatchesRegex(t *testing.T) {
	for _, s := range append(indexCases, fuzzSeeds...) {
		checkRemoval(t, s)
	}
}

// FuzzRemoveEmoji: the table-driven removal, counting and FindAll agree
// with emojiRE's own matching on arbitrary bytes, in every option mode.
func FuzzRemoveEmoji(f *testing.F) {
	for _, s := range append(indexCases, fuzzSeeds...) {
		f.Add(s)
	}
	f.Fuzz(checkRemoval)
}

func checkRemoval(t *testing.T, s string) {
	t.Helper()
	for _, opts := range removalOptions {
		if got, want := removeEmoji(s, opts), regexRemoveEmoji(s, opts); got != want {
			t.Fatalf("removeEmoji(%+q, %+v) = %+q, regexp path %+q", s, opts, got, want)
		}
	}
	if got, want := FindAll(s), regexFindAll(s); !slices.Equal(got, want) {
		t.Fatalf("FindAll(%+q) = %+q, regexp %+q", s, got, want)
	}
}
