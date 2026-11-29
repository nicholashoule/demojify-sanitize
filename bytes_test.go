// Tests for the v1.3.0 []byte entry points (SanitizeBytes,
// ContainsEmojiBytes) and the allocation-free path every detection and
// removal function now takes on text with no emoji codepoint.

package demojify_test

import (
	"strings"
	"testing"

	demojify "github.com/nicholashoule/demojify-sanitize"
)

// bytesInputs mixes clean text (ASCII, CJK, typographic punctuation whose
// UTF-8 shares a lead byte with emoji), emoji, script joiners and invalid
// UTF-8.
var bytesInputs = []string{
	"",
	"plain ASCII text",
	"\u4E2D\u6587\u6587\u672C",
	"em dash \u2014 \u201Cquoted\u201D \u2026",
	"done \u2705 deploy \U0001F680",
	"  spaced   out  \U0001F680  \n\n\n\nnext",
	"\u0915\u094D\u200D\u0937 \U0001F600",
	"\U0001F468\u200D\U0001F469\u200D\U0001F467 family",
	"1\uFE0F\u20E3 keycap, \u00A9\uFE0F 2026",
	"check \u2714 gear \u2699\uFE0F",
	"a\xffb\U0001F680c\xF0\x9F",
}

// bytesOptions covers the zero value, both presets and the allow lists.
func bytesOptions() map[string]demojify.Options {
	safeNorm := demojify.SafeOptions()
	safeNorm.NormalizeWhitespace = true
	allowed := demojify.SafeOptions()
	allowed.AllowedEmojis = []string{"\U0001F680"}
	ranges := demojify.Options{RemoveEmojis: true, AllowedRanges: demojify.TechnicalSymbolRanges()}
	return map[string]demojify.Options{
		"zero":            {},
		"remove":          {RemoveEmojis: true},
		"default":         demojify.DefaultOptions(),
		"safe":            demojify.SafeOptions(),
		"safe+normalize":  safeNorm,
		"allowed emojis":  allowed,
		"allowed ranges":  ranges,
		"normalize only":  {NormalizeWhitespace: true},
		"script no strip": {ScriptAware: true},
	}
}

func TestSanitizeBytesMatchesSanitize(t *testing.T) {
	for name, opts := range bytesOptions() {
		for _, in := range bytesInputs {
			b := []byte(in)
			got := demojify.SanitizeBytes(b, opts)
			if want := demojify.Sanitize(in, opts); string(got) != want {
				t.Errorf("%s: SanitizeBytes(%+q) = %+q, Sanitize = %+q", name, in, got, want)
			}
			if string(b) != in {
				t.Errorf("%s: SanitizeBytes modified its input %+q to %+q", name, in, b)
			}
		}
	}
}

func TestContainsEmojiBytesMatchesContainsEmojiWith(t *testing.T) {
	for name, opts := range bytesOptions() {
		for _, in := range bytesInputs {
			got := demojify.ContainsEmojiBytes([]byte(in), opts)
			if want := demojify.ContainsEmojiWith(in, opts); got != want {
				t.Errorf("%s: ContainsEmojiBytes(%+q) = %v, ContainsEmojiWith = %v", name, in, got, want)
			}
		}
	}
	for _, in := range bytesInputs {
		if got, want := demojify.ContainsEmojiBytes([]byte(in), demojify.Options{}), demojify.ContainsEmoji(in); got != want {
			t.Errorf("zero Options: ContainsEmojiBytes(%+q) = %v, ContainsEmoji = %v", in, got, want)
		}
	}
}

// TestSanitizeBytesAliasing: an unchanged result is the input slice itself;
// a changed one is a new slice.
func TestSanitizeBytesAliasing(t *testing.T) {
	clean := []byte("no emoji here \u2014 only text")
	if got := demojify.SanitizeBytes(clean, demojify.SafeOptions()); &got[0] != &clean[0] || len(got) != len(clean) {
		t.Error("clean input: SanitizeBytes did not return the input slice")
	}
	// A joiner in Indic text matches the emoji class but ScriptAware keeps
	// it: the result is unchanged, so it is still the input slice.
	indic := []byte("\u0915\u094D\u200D\u0937")
	if got := demojify.SanitizeBytes(indic, demojify.SafeOptions()); &got[0] != &indic[0] {
		t.Error("unchanged Indic input: SanitizeBytes did not return the input slice")
	}
	dirty := []byte("go \U0001F680")
	got := demojify.SanitizeBytes(dirty, demojify.SafeOptions())
	if string(got) != "go " {
		t.Fatalf("SanitizeBytes = %q, want %q", got, "go ")
	}
	got[0] = 'X'
	if string(dirty) != "go \U0001F680" {
		t.Error("changed result aliases the input")
	}
	if got := demojify.SanitizeBytes(nil, demojify.SafeOptions()); got != nil {
		t.Errorf("SanitizeBytes(nil) = %q, want nil", got)
	}
}

// TestCleanInputDoesNotAllocate pins the fast path: text with no emoji
// codepoint (and, where whitespace is normalized, already normalized) costs
// a byte scan and no allocation, for the []byte forms and for the string
// functions that return their input unchanged.
func TestCleanInputDoesNotAllocate(t *testing.T) {
	clean := strings.TrimSpace(strings.Repeat("ASCII, \u4E2D\u6587 and \u2014 \u201Cpunctuation\u201D. ", 64))
	cleanBytes := []byte(clean)
	safe := demojify.SafeOptions()
	allowed := demojify.SafeOptions()
	allowed.AllowedEmojis = []string{"\U0001F680"}
	def := demojify.DefaultOptions()
	var (
		sinkS string
		sinkB []byte
		sinkT bool
		sinkN int
	)
	checks := map[string]func(){
		"SanitizeBytes(safe)":      func() { sinkB = demojify.SanitizeBytes(cleanBytes, safe) },
		"SanitizeBytes(allowed)":   func() { sinkB = demojify.SanitizeBytes(cleanBytes, allowed) },
		"SanitizeBytes(default)":   func() { sinkB = demojify.SanitizeBytes(cleanBytes, def) },
		"ContainsEmojiBytes(zero)": func() { sinkT = demojify.ContainsEmojiBytes(cleanBytes, demojify.Options{}) },
		"ContainsEmojiBytes(safe)": func() { sinkT = demojify.ContainsEmojiBytes(cleanBytes, safe) },
		"Demojify":                 func() { sinkS = demojify.Demojify(clean) },
		"ContainsEmoji":            func() { sinkT = demojify.ContainsEmoji(clean) },
		"ContainsEmojiWith(safe)":  func() { sinkT = demojify.ContainsEmojiWith(clean, safe) },
		"CountEmoji":               func() { sinkN = demojify.CountEmoji(clean) },
		"Sanitize(safe)":           func() { sinkS = demojify.Sanitize(clean, safe) },
		"Sanitize(default)":        func() { sinkS = demojify.Sanitize(clean, def) },
		"SanitizeSafe":             func() { sinkS = demojify.SanitizeSafe(clean) },
		"Sanitize(allowed)":        func() { sinkS = demojify.Sanitize(clean, allowed) },
		"Normalize":                func() { sinkS = demojify.Normalize(clean) },
		"FindAll":                  func() { sinkT = demojify.FindAll(clean) == nil },
		"BytesSaved":               func() { sinkN = demojify.BytesSaved(clean) },
	}
	for name, fn := range checks {
		if n := testing.AllocsPerRun(50, fn); n != 0 {
			t.Errorf("%s on clean input: %v allocs/op, want 0", name, n)
		}
	}
	_, _, _, _ = sinkS, sinkB, sinkT, sinkN
}

// TestEmojiDenseInputAllocatesOnce pins the removal path: however many
// emoji the text holds, removing them costs one allocation, the result.
func TestEmojiDenseInputAllocatesOnce(t *testing.T) {
	dense := strings.Repeat("ok \u2705 go \U0001F680 \u2764\uFE0F ", 500)
	scriptAware := demojify.Options{RemoveEmojis: true, ScriptAware: true}
	var sink string
	if n := testing.AllocsPerRun(20, func() { sink = demojify.Demojify(dense) }); n != 1 {
		t.Errorf("Demojify on emoji-dense input: %v allocs/op, want 1", n)
	}
	if n := testing.AllocsPerRun(20, func() { sink = demojify.Sanitize(dense, scriptAware) }); n != 1 {
		t.Errorf("Sanitize(ScriptAware) on emoji-dense input: %v allocs/op, want 1", n)
	}
	_ = sink
}
