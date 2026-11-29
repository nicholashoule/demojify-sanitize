// Coverage of the emoji ranges against the Unicode Emoji data file in
// testdata/emoji-data.txt (comments stripped by scripts/emojidata.go).
//
// The test pins two things: every emoji codepoint the file lists is removed,
// except the exact set docs/unicode-coverage.md says is kept, and the file's
// version is UnicodeVersion. A new Unicode release is then one command and
// one test run: whatever it adds outside the ranges fails here by codepoint.

package demojify_test

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"

	demojify "github.com/nicholashoule/demojify-sanitize"
)

// cpRange is an inclusive codepoint range from the data file.
type cpRange struct{ lo, hi rune }

func (r cpRange) has(c rune) bool { return r.lo <= c && c <= r.hi }

// keptEmoji are the emoji codepoints the ranges leave alone on purpose. Each
// group is a row in docs/unicode-coverage.md, "What is intentionally NOT
// removed".
var (
	// Keycap bases: the digit, # and * a keycap sequence is built on.
	keptKeycapBases = []cpRange{{0x23, 0x23}, {0x2A, 0x2A}, {0x30, 0x39}}

	// Text-default symbols outside the matched blocks: legal signs,
	// punctuation, arrows and the keyboard. An emoji presentation selector
	// after one is still removed, leaving the symbol in its text form.
	keptTextSymbols = []cpRange{
		{0xA9, 0xA9}, {0xAE, 0xAE}, {0x2122, 0x2122}, // (c) (R) TM
		{0x203C, 0x203C}, {0x2049, 0x2049}, // double exclamation, exclamation question
		{0x2194, 0x2199}, {0x21A9, 0x21AA}, // arrows
		{0x2328, 0x2328}, // keyboard
	}

	// Unassigned codepoints Unicode reserves for future pictographs.
	keptReserved = []cpRange{{0x1FC00, 0x1FFFD}}
)

func inAny(rs []cpRange, c rune) bool {
	for _, r := range rs {
		if r.has(c) {
			return true
		}
	}
	return false
}

// readEmojiData parses testdata/emoji-data.txt into its version and the
// ranges listed for each property.
func readEmojiData(t *testing.T) (version string, props map[string][]cpRange) {
	t.Helper()
	f, err := os.Open("testdata/emoji-data.txt")
	if err != nil {
		t.Fatalf("open emoji data: %v", err)
	}
	defer func() { _ = f.Close() }()
	props = map[string][]cpRange{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if v, ok := strings.CutPrefix(line, "# Version:"); ok {
			version = strings.TrimSpace(v)
		}
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		cps, prop, ok := strings.Cut(line, ";")
		if !ok {
			continue
		}
		lo, hi, isRange := strings.Cut(strings.TrimSpace(cps), "..")
		if !isRange {
			hi = lo
		}
		r := cpRange{lo: parseCP(t, lo), hi: parseCP(t, hi)}
		props[strings.TrimSpace(prop)] = append(props[strings.TrimSpace(prop)], r)
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("read emoji data: %v", err)
	}
	return version, props
}

func parseCP(t *testing.T, s string) rune {
	t.Helper()
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		t.Fatalf("bad codepoint %q: %v", s, err)
	}
	return rune(v)
}

// TestUnicodeEmojiData checks every codepoint of every emoji property.
func TestUnicodeEmojiData(t *testing.T) {
	version, props := readEmojiData(t)
	if version != demojify.UnicodeVersion {
		t.Errorf("testdata is Unicode %s, UnicodeVersion is %s: update one to match", version, demojify.UnicodeVersion)
	}
	for _, p := range []string{"Emoji", "Emoji_Presentation", "Emoji_Modifier",
		"Emoji_Modifier_Base", "Emoji_Component", "Extended_Pictographic"} {
		if len(props[p]) == 0 {
			t.Fatalf("no %s entries in testdata/emoji-data.txt", p)
		}
	}

	// kept reports whether c, listed under prop, is meant to survive.
	kept := func(prop string, c rune) bool {
		switch prop {
		case "Emoji":
			return inAny(keptKeycapBases, c) || inAny(keptTextSymbols, c)
		case "Emoji_Component":
			return inAny(keptKeycapBases, c)
		case "Extended_Pictographic":
			return inAny(keptTextSymbols, c) || inAny(keptReserved, c)
		}
		return false // Emoji_Presentation and the modifiers: always removed
	}

	seenKept := map[rune]bool{}
	for prop, ranges := range props {
		for _, r := range ranges {
			for c := r.lo; c <= r.hi; c++ {
				s := string(c)
				removed := demojify.Demojify(s) == ""
				if removed != demojify.ContainsEmoji(s) {
					t.Errorf("U+%04X: Demojify and ContainsEmoji disagree", c)
				}
				switch want := kept(prop, c); {
				case want && removed:
					t.Errorf("U+%04X (%s) is removed but listed as kept: drop it from the kept list and docs/unicode-coverage.md", c, prop)
				case !want && !removed:
					t.Errorf("U+%04X (%s) is not removed: extend the emoji ranges or document it as kept", c, prop)
				case want:
					seenKept[c] = true
				}
			}
		}
	}

	// Every kept codepoint must still be an emoji in the data, or the list
	// (and the docs) carry a stale entry.
	for _, group := range [][]cpRange{keptKeycapBases, keptTextSymbols} {
		for _, r := range group {
			for c := r.lo; c <= r.hi; c++ {
				if !seenKept[c] {
					t.Errorf("U+%04X is listed as kept but is no longer an emoji in Unicode %s", c, version)
				}
			}
		}
	}
}

// TestUnicodeEmojiSequences spells out what happens to each kind of
// multi-codepoint emoji: every one is removed whole, except a keycap, which
// leaves its base, and a text symbol's presentation selector, which leaves
// the symbol.
func TestUnicodeEmojiSequences(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"flag (regional indicator pair)", "\U0001F1FA\U0001F1F8", ""},
		{"lone regional indicator", "\U0001F1FA", ""},
		{"subdivision flag (tag sequence)", "\U0001F3F4\U000E0067\U000E0062\U000E0065\U000E006E\U000E0067\U000E007F", ""},
		{"skin-tone modifier sequence", "\U0001F44D\U0001F3FD", ""},
		{"bare skin-tone modifier", "\U0001F3FF", ""},
		{"hair component", "\U0001F468\u200D\U0001F9B0", ""},
		{"ZWJ family", "\U0001F468\u200D\U0001F469\u200D\U0001F467", ""},
		{"ZWJ with modifiers", "\U0001F9D1\U0001F3FB\u200D\U0001F91D\u200D\U0001F9D1\U0001F3FF", ""},
		{"keycap", "1\uFE0F\u20E3", "1"},
		{"keycap without selector", "#\u20E3", "#"},
		{"copyright with emoji selector", "\u00A9\uFE0F", "\u00A9"},
		{"double exclamation with emoji selector", "\u203C\uFE0F", "\u203C"},
	}
	for _, c := range cases {
		for _, opts := range []demojify.Options{{RemoveEmojis: true}, demojify.SafeOptions()} {
			if got := demojify.Sanitize(c.in, opts); got != c.want {
				t.Errorf("%s, ScriptAware=%v: Sanitize(%+q) = %+q, want %+q", c.name, opts.ScriptAware, c.in, got, c.want)
			}
		}
	}
}
