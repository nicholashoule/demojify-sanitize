// Tests for closeGaps beyond the cases of docs/spacing.md: that it changes
// nothing but spaces and tabs beside an edit, and takes linear time.

package demojify

import (
	"strings"
	"testing"
	"time"
)

func TestCloseGaps(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"code span", "`ok \u2705` and `\u2705 ok`", "`ok` and `ok`"},
		{"CJK punctuation", "\u5b8c\u6210 \u2705\u3002", "\u5b8c\u6210\u3002"},
		{"curly quotes", "\u201c\u2705 ok \u2705\u201d", "\u201cok\u201d"},
		{"port", "listen \u2705:8080", "listen :8080"},
		{"opening quote after a closed one", "\"a\" \u2705\"b\"", `"a" "b"`},
		{"each line counts its own quotes", "it's\n'\u2705 ok'", "it's\n'ok'"},
		{"CR line breaks", "a \u2705\r\u2705 b\r", "a\rb\r"},
		{"keycap", "1\ufe0f\u20e3 First", "1 First"},
		{"two on one line, one on the next", "\u2705 a \u2705 b\n  \u2705 c", "a b\n  c"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cleaned, edits := removeEmojiEdits(tt.in, SafeOptions())
			if got := closeGaps(cleaned, edits, fileStyle{}); got != tt.want {
				t.Errorf("%q gives %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// TestReplacementEdits verifies that a key mapped to itself, which is how a
// character is preserved, leaves the spacing around it alone, and that one
// mapped to nothing is a removal.
func TestReplacementEdits(t *testing.T) {
	// Two tokens that merge, with a removal between them, are one edit.
	repl := DefaultReplacements()
	var edits []edit
	cleaned := applyReplacerEdits("\u2705\u2726\u2726\u2705  a", repl, sortedKeys(repl), true, &edits)
	if got, want := closeGaps(cleaned, edits, fileStyle{}), "[PASS] a"; got != want {
		t.Errorf("merged tokens: got %q, want %q", got, want)
	}

	repl = map[string]string{"\u2192": "\u2192", "\u2705": "", "\u274c": "[FAIL]"}
	edits = nil
	cleaned = applyReplacerEdits("a  \u2192  b  \u2705  c  \u274c  d  e", repl, sortedKeys(repl), true, &edits)
	if got, want := closeGaps(cleaned, edits, fileStyle{}), "a  \u2192  b c [FAIL] d  e"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestCloseGapsLinear verifies that one long line full of emoji and quotes
// takes time in proportion to its length.
func TestCloseGapsLinear(t *testing.T) {
	start := time.Now()
	for _, unit := range []string{"\u2705 ", "\"\u2705 ", " \u2705*", "\u2705", "\u2705\n", "   \u2705   x"} {
		text := strings.Repeat(unit, 1<<20/len(unit))
		cleaned, edits := removeEmojiEdits(text, SafeOptions())
		closeGaps(cleaned, edits, fileStyle{})
		repl := DefaultReplacements()
		edits = nil
		cleaned = applyReplacerEdits(text, repl, sortedKeys(repl), true, &edits)
		closeGaps(cleaned, edits, fileStyle{})
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("12 files of 1 MiB took %v", d)
	}
}

// FuzzCloseGaps checks that closeGaps removes nothing but spaces and tabs, and
// leaves lines without an edit alone.
func FuzzCloseGaps(f *testing.F) {
	for _, s := range []string{"a \u2705 b", "\"\u2705 \\n\"", "\t\u2705 \u274c\r\n x  y", "\u2705 \u2705", "(\u2705 \U0001F99A)", " \U0001F99A \u2705 \u2705"} {
		f.Add(s)
	}
	f.Add("\u2705\u2726\u2726\u2705 00")
	f.Add("[PASS] \u2705 a")
	f.Add("\u2726\u2705\u2726")
	f.Add("\u2727\u2726 a")
	maps := []map[string]string{
		DefaultReplacements(),
		// Values a caller may choose: spaces, line breaks, nothing, the key.
		{"\u2705": " ", "\u274c": "", "\u26a0": " x \n", "\U0001F680": "\U0001F680", "a": "  ", "\u2726": "[PASS]", "\u2727": "[PASS] "},
	}
	strip := strings.NewReplacer(" ", "", "\t", "")
	f.Fuzz(func(t *testing.T, s string) {
		type cleaned struct {
			text  string
			edits []edit
			lines bool // a line of text is a line of s
		}
		removed, removals := removeEmojiEdits(s, SafeOptions())
		if want := removeEmoji(s, SafeOptions()); removed != want {
			t.Fatalf("removeEmojiEdits(%q) = %q, want %q", s, removed, want)
		}
		texts := []cleaned{{removed, removals, true}}
		for i, repl := range maps {
			var subs []edit
			replaced := applyReplacerEdits(s, repl, sortedKeys(repl), true, &subs)
			if want := applyReplacer(s, repl, sortedKeys(repl), true); replaced != want {
				t.Fatalf("applyReplacerEdits(%q) = %q, want %q", s, replaced, want)
			}
			texts = append(texts, cleaned{replaced, subs, i == 0})
		}
		for _, c := range texts {
			for _, style := range []fileStyle{{}, {trailing: keepLineBreaks}, {trailing: keepTrailing}} {
				got := closeGaps(c.text, c.edits, style)
				if strip.Replace(got) != strip.Replace(c.text) {
					t.Errorf("closeGaps(%q) = %q: more than spaces changed", c.text, got)
				}
				if !c.lines {
					continue
				}
				before, in, out := strings.Split(c.text, "\n"), strings.Split(s, "\n"), strings.Split(got, "\n")
				if len(before) != len(out) || len(in) != len(out) {
					t.Fatalf("closeGaps(%q) = %q: lines changed", c.text, got)
				}
				for i := range in {
					if in[i] == before[i] && out[i] != in[i] {
						t.Errorf("line %q became %q", in[i], out[i])
					}
				}
			}
		}
	})
}
