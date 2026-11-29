// Emoji detection and removal: the emojiRE character class, Demojify,
// ContainsEmoji, CountEmoji, BytesSaved, and TechnicalSymbolRanges.
//
// emojiRE is the single source of truth for what counts as emoji; every other
// file (sanitize.go, replace.go, scan.go) matches through it rather than
// defining ranges of its own. It matches one codepoint at a time, so ZWJ
// sequences and variation selectors are stripped piecewise. emojiTable and
// emojiLead are read from emojiRE's compiled character class at init, never
// written by hand: indexEmoji uses them to skip text that holds no emoji
// codepoint without running the regex, and emojiLen to test one position in
// constant time. demojifyAllowed and demojifyPreserving implement
// Options.AllowedRanges and Options.AllowedEmojis; the latter protects the
// allowed occurrences by marking their bytes in place (allowedSpans), so no
// input text can collide with the mechanism.
// Range rationale: docs/unicode-coverage.md; speed: docs/performance.md.

package demojify

import (
	"regexp"
	"regexp/syntax"
	"strings"
	"unicode"
	"unicode/utf8"
)

// UnicodeVersion is the Unicode (and Unicode Emoji) version the emoji ranges
// were last checked against: every codepoint the Unicode Character Database
// of that version marks Emoji_Presentation is removed, and the few emoji it
// keeps are listed in docs/unicode-coverage.md. The ranges change only in a
// minor release, noted in the CHANGELOG, so pinning the module version pins
// what is removed. Added in v1.3.0.
const UnicodeVersion = "17.0"

// emojiRE is a character class that matches individual emoji-related codepoints:
// pictographic symbols, Zero Width Joiner (U+200D), variation selectors
// (U+FE00–U+FE0F), and Combining Enclosing Keycap (U+20E3). Each codepoint is
// matched and removed independently -- ZWJ and variation selectors are stripped
// as isolated characters, not as part of a multi-codepoint sequence.
// The ranges cover the emoji assignments through [UnicodeVersion].
//
// Ranges covered:
//
//	U+2139           Information Source
//	U+231A–U+231B   Watch, Hourglass Done
//	U+23CF           Eject Symbol
//	U+23E9–U+23F3   Fast-forward, hourglass, etc.
//	U+23F8–U+23FA   Pause, Stop, Record
//	U+24C2           Circled M
//	U+25AA–U+25AB   Small squares
//	U+25B6           Play button
//	U+25C0           Reverse button
//	U+25FB–U+25FE   Medium squares
//	U+2600–U+27BF   Miscellaneous Symbols + Dingbats
//	U+2934–U+2935   Curved arrows
//	U+2B05–U+2B07   Directional arrows
//	U+2B1B–U+2B1C   Large squares
//	U+2B50           Star
//	U+2B55           Circle
//	U+3030           Wavy dash
//	U+303D           Part alternation mark
//	U+3297           Circled Congratulation
//	U+3299           Circled Secret
//	U+1F000–U+1FAFF All supplementary emoji blocks (incl. Regional Indicators,
//	                 skin-tone modifiers, and new Emoji 17.0 additions)
//	U+200D           Zero Width Joiner (stripped as an individual codepoint)
//	U+20E3           Combining Enclosing Keycap
//	U+E0020–U+E007F  Tags block (subdivision flag tag sequences: England, Scotland, Wales)
//	U+FE00–U+FE0F   Variation Selectors 1–16
var emojiRE = regexp.MustCompile(
	`[\x{2139}` +
		`\x{231A}-\x{231B}` +
		`\x{23CF}` +
		`\x{23E9}-\x{23F3}` +
		`\x{23F8}-\x{23FA}` +
		`\x{24C2}` +
		`\x{25AA}-\x{25AB}` +
		`\x{25B6}` +
		`\x{25C0}` +
		`\x{25FB}-\x{25FE}` +
		`\x{2600}-\x{27BF}` +
		`\x{2934}-\x{2935}` +
		`\x{2B05}-\x{2B07}` +
		`\x{2B1B}-\x{2B1C}` +
		`\x{2B50}` +
		`\x{2B55}` +
		`\x{3030}` +
		`\x{303D}` +
		`\x{3297}` +
		`\x{3299}` +
		`\x{1F000}-\x{1FAFF}` +
		`\x{200D}` +
		`\x{20E3}` +
		`\x{E0020}-\x{E007F}` +
		`\x{FE00}-\x{FE0F}]`,
)

// emojiRanges is emojiRE's character class as sorted, merged [lo, hi] rune
// pairs, read back from the compiled pattern so the class is defined once.
var emojiRanges = classRanges(emojiRE.String())

// emojiTable holds emojiRanges for [unicode.Is]: a rune is in it exactly
// when emojiRE matches that rune alone.
var emojiTable = rangeTable(emojiRanges)

// emojiLead marks every byte that begins the UTF-8 encoding of a rune in
// emojiTable (0xE2, 0xE3, 0xEF, 0xF0 and 0xF3 for the current ranges). No
// ASCII byte, continuation byte or two-byte lead is marked, so most text is
// rejected one byte compare at a time.
var emojiLead = leadBytes(emojiRanges)

// classRanges parses pattern, which must be a single character class as
// emojiRE is, with the flags [regexp.Compile] uses, and returns the class.
func classRanges(pattern string) []rune {
	re, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil || re.Op != syntax.OpCharClass {
		panic("demojify: emojiRE must be a single character class")
	}
	return re.Rune
}

// rangeTable converts sorted [lo, hi] rune pairs to a [unicode.RangeTable].
func rangeTable(pairs []rune) *unicode.RangeTable {
	t := &unicode.RangeTable{}
	for i := 0; i+1 < len(pairs); i += 2 {
		lo, hi := pairs[i], pairs[i+1]
		if lo <= 0xFFFF {
			h := min(hi, 0xFFFF)
			t.R16 = append(t.R16, unicode.Range16{Lo: uint16(lo), Hi: uint16(h), Stride: 1})
			if h <= unicode.MaxLatin1 {
				t.LatinOffset++
			}
			if hi <= 0xFFFF {
				continue
			}
			lo = 0x10000
		}
		t.R32 = append(t.R32, unicode.Range32{Lo: uint32(lo), Hi: uint32(hi), Stride: 1})
	}
	return t
}

// leadBytes marks the first UTF-8 byte of every rune in the [lo, hi] pairs.
func leadBytes(pairs []rune) (lead [256]bool) {
	var buf [utf8.UTFMax]byte
	for i := 0; i+1 < len(pairs); i += 2 {
		for r := pairs[i]; r <= pairs[i+1]; r++ {
			utf8.EncodeRune(buf[:], r)
			lead[buf[0]] = true
		}
	}
	return lead
}

// isEmojiRune reports whether emojiRE matches r alone.
func isEmojiRune(r rune) bool {
	return unicode.Is(emojiTable, r)
}

// findEmoji returns the first codepoint in s that emojiRE matches: its byte
// offset, its encoded length and the rune, or (-1, 0, 0) when there is none.
// The offset and length are those emojiRE.FindStringIndex(s) reports, at a
// fraction of the cost. Bytes that cannot begin an emoji codepoint are
// skipped one at a time; at a byte that can, the rune is decoded exactly as
// the regexp package decodes it (invalid UTF-8 is one RuneError byte), so
// both visit the same rune starts. Every emojiRE match is one codepoint, so
// calling findEmoji again past each match finds what FindAllStringIndex
// finds.
func findEmoji(s string) (start, size int, r rune) {
	for i := 0; i < len(s); {
		if !emojiLead[s[i]] {
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if isEmojiRune(r) {
			return i, size, r
		}
		i += size
	}
	return -1, 0, 0
}

// indexEmoji returns the byte offset of the first emoji codepoint in s, or
// -1 (see [findEmoji]).
func indexEmoji(s string) int {
	i, _, _ := findEmoji(s)
	return i
}

// removeEmojiWhere returns text without each emoji codepoint for which drop
// reports true, or without all of them when drop is nil. drop receives the
// codepoint's byte span in text and the rune. Text from which nothing is
// dropped is returned as is.
func removeEmojiWhere(text string, drop func(text string, start, end int, r rune) bool) string {
	var b strings.Builder
	last := 0
	for i := 0; i < len(text); {
		j, size, r := findEmoji(text[i:])
		if j < 0 {
			break
		}
		start, end := i+j, i+j+size
		i = end
		if drop != nil && !drop(text, start, end, r) {
			continue
		}
		if last == 0 && b.Cap() == 0 {
			b.Grow(len(text))
		}
		b.WriteString(text[last:start])
		last = end
	}
	if last == 0 && b.Cap() == 0 {
		return text
	}
	b.WriteString(text[last:])
	return b.String()
}

// indexEmojiBytes is [indexEmoji] for a byte slice.
func indexEmojiBytes(b []byte) int {
	for i := 0; i < len(b); {
		if !emojiLead[b[i]] {
			i++
			continue
		}
		r, size := utf8.DecodeRune(b[i:])
		if isEmojiRune(r) {
			return i
		}
		i += size
	}
	return -1
}

// emojiLen returns the byte length of the emoji codepoint s begins with, or
// 0 when it does not begin with one. The per-position walks ([Replace],
// [ReplaceCount], the scanner's matches) ask this once per rune, so it must
// look at that rune only: emojiRE.FindStringIndex(s) searches all of s for
// a later match, which made each of those walks quadratic in the input
// length before v1.3.0.
func emojiLen(s string) int {
	if s == "" || !emojiLead[s[0]] {
		return 0
	}
	r, size := utf8.DecodeRuneInString(s)
	if isEmojiRune(r) {
		return size
	}
	return 0
}

// Demojify removes emoji-related codepoints recognized by the package.
// Surrounding ASCII and non-emoji Unicode text is left unchanged.
// Text with no emoji codepoint is returned as is, without allocating.
func Demojify(text string) string {
	return removeEmojiWhere(text, nil)
}

// ContainsEmoji reports whether text contains at least one emoji or
// Unicode pictographic character recognized by [Demojify].
// ContainsEmoji does not allocate and is safe for concurrent use.
func ContainsEmoji(text string) bool {
	return indexEmoji(text) >= 0
}

// CountEmoji returns the number of emoji codepoint occurrences found in
// text. Each matched codepoint (including ZWJ, variation selectors, and
// other combining characters) counts as one occurrence.
// CountEmoji does not allocate and is safe for concurrent use.
func CountEmoji(text string) int {
	n := 0
	for i := 0; i < len(text); {
		j, size, _ := findEmoji(text[i:])
		if j < 0 {
			break
		}
		n++
		i += j + size
	}
	return n
}

// BytesSaved returns the number of bytes that [Demojify] would remove from
// text. It is equivalent to
// len(text) - len([Demojify](text)).
// BytesSaved is safe for concurrent use.
func BytesSaved(text string) int {
	return len(text) - len(Demojify(text))
}

// technicalSymbols is a Unicode range table covering technical symbols that
// overlap with the emojiRE character class but are not emoji clutter. These
// include check marks, ballot boxes, warning signs, gear symbols, card suits,
// stars, and music notation characters that LLMs commonly produce in
// structured output.
var technicalSymbols = &unicode.RangeTable{
	R16: []unicode.Range16{
		{Lo: 0x2605, Hi: 0x2606, Stride: 1}, // Black/White Star
		{Lo: 0x2610, Hi: 0x2612, Stride: 1}, // Ballot Box variants
		{Lo: 0x2660, Hi: 0x2667, Stride: 1}, // Card suits
		{Lo: 0x266D, Hi: 0x266F, Stride: 1}, // Music notation
		{Lo: 0x2696, Hi: 0x2696, Stride: 1}, // Scales (balance)
		{Lo: 0x2699, Hi: 0x2699, Stride: 1}, // Gear
		{Lo: 0x269B, Hi: 0x269B, Stride: 1}, // Atom Symbol
		{Lo: 0x26A0, Hi: 0x26A0, Stride: 1}, // Warning Sign
		{Lo: 0x2713, Hi: 0x2714, Stride: 1}, // Check Marks
		{Lo: 0x2715, Hi: 0x2718, Stride: 1}, // Multiplication/Ballot X
		{Lo: 0x271A, Hi: 0x271A, Stride: 1}, // Heavy Greek Cross
	},
}

// TechnicalSymbolRanges returns Unicode range tables covering technical
// symbols commonly produced by LLMs that fall within the emoji regex range
// but are not emoji clutter. Pass the result to [Options.AllowedRanges] to
// preserve these symbols during sanitization:
//
//	opts := demojify.DefaultOptions()
//	opts.AllowedRanges = demojify.TechnicalSymbolRanges()
//	clean := demojify.Sanitize(text, opts)
//
// Covered symbols include check marks, ballot boxes, warning signs, gears,
// card suits, stars, and music notation characters.
func TechnicalSymbolRanges() []*unicode.RangeTable {
	return []*unicode.RangeTable{technicalSymbols}
}

// demojifyAllowed removes emoji codepoints from text while preserving any rune
// that belongs to at least one of the provided Unicode range tables. Callers
// pass this from [Sanitize] when len(opts.AllowedRanges) > 0 (a non-empty slice).
func demojifyAllowed(text string, allowed []*unicode.RangeTable) string {
	return removeEmojiWhere(text, func(_ string, _, _ int, r rune) bool {
		return !unicode.IsOneOf(allowed, r)
	})
}

// demojifyPreserving removes emoji codepoints from text while preserving
// specific emoji strings listed in allowedEmojis and any rune belonging to
// the provided Unicode range tables. Longer allowed strings are matched
// before shorter sub-sequences to handle variation-selector and ZWJ
// sequences correctly; each leftmost occurrence that does not overlap one
// already protected is kept (see [allowedSpans]).
//
// The occurrences are protected by marking their bytes in place. Earlier
// releases swapped Unicode noncharacter placeholders into the text and
// restored them afterwards; input that already held the placeholder
// characters (all 34 noncharacters plus the fallback sequence), or an
// allowed string that matched inside a placeholder (a digit), corrupted the
// output. Marking bytes has no such collision.
//
// Empty strings in allowedEmojis are ignored.
func demojifyPreserving(text string, allowedEmojis []string, allowedRanges []*unicode.RangeTable) string {
	return demojifyProtected(text, allowedRanges, allowedSpans(text, allowedEmojis))
}

// demojifyProtected removes every emoji codepoint from text except a rune in
// allowed and one starting at a byte protected marks (nil protects nothing).
// It is the v1 removal rule: a Zero Width Joiner or a variation selector is
// removed wherever it appears (see [demojifyScriptAware] for the
// script-aware rule).
func demojifyProtected(text string, allowed []*unicode.RangeTable, protected []bool) string {
	return removeEmojiWhere(text, func(_ string, start, _ int, r rune) bool {
		return !keptByOptions(start, r, allowed, protected)
	})
}

// keptByOptions reports whether the emoji codepoint r starting at byte start
// is kept by an allow list: it starts at a byte protected marks (an allowed
// emoji, from [allowedSpans]) or belongs to a table in allowed.
func keptByOptions(start int, r rune, allowed []*unicode.RangeTable, protected []bool) bool {
	return (start < len(protected) && protected[start]) ||
		(len(allowed) > 0 && unicode.IsOneOf(allowed, r))
}
