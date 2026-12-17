// Tests for the whitespace styles of filestyle.go: what each keeps or writes,
// and that applying one twice changes nothing more.

package demojify

import "testing"

func TestNormalizeFileStyle(t *testing.T) {
	md := fileStyle{trailing: keepLineBreaks}
	keep := fileStyle{trailing: keepTrailing}
	tests := []struct {
		name              string
		style             fileStyle
		original, cleaned string
		want              string
	}{
		{"Markdown line break kept, one space trimmed", md, "a  b  \nc \nd\n", "a  b  \nc \nd\n", "a b  \nc\nd\n"},
		{"Markdown line break after an emoji", md, "a \u2705  \nb\n", "a   \nb\n", "a  \nb\n"},
		{"Markdown, space before a removed emoji goes", md, "a  \u2705\nb\n", "a  \nb\n", "a\nb\n"},
		{"Markdown, blank lines", md, "a  \n  \n  \nb\n", "a  \n  \n  \nb\n", "a  \n  \nb\n"},
		{"Markdown CRLF", md, "a  \r\nb \r\n", "a  \r\nb \r\n", "a  \r\nb\r\n"},
		{"keep all", keep, "a \t\nb  c \n", "a \t\nb  c \n", "a \t\nb c \n"},
		{"LF asked for", fileStyle{eol: "\n"}, "a\r\nb\r\n", "a\r\nb\r\n", "a\nb\n"},
		{"CRLF asked for", fileStyle{eol: "\r\n"}, "a\nb\n", "a\nb\n", "a\r\nb\r\n"},
		{"CRLF asked for and present", fileStyle{eol: "\r\n"}, "a\r\nb\r\n", "a\r\nb\r\n", "a\r\nb\r\n"},
		{"CR asked for", fileStyle{eol: "\r"}, "a\nb\n", "a\nb\n", "a\rb\r"},
		{"newline asked for", fileStyle{finalNewline: true}, "a", "a", "a\n"},
		{"newline and CRLF asked for", fileStyle{finalNewline: true, eol: "\r\n"}, "a", "a", "a\r\n"},
		{"newline asked for, empty file", fileStyle{finalNewline: true}, "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := normalizeFile(tt.original, tt.cleaned, tt.style)
			if got != tt.want {
				t.Errorf("normalizeFile(%q) = %q, want %q", tt.original, got, tt.want)
			}
			if again := normalizeFile(got, got, tt.style); again != got {
				t.Errorf("second run: %q, then %q", got, again)
			}
		})
	}
}

// FuzzNormalizeFileStyle checks that keeping spaces at the end of lines changes
// nothing else, and that a second run changes nothing.
func FuzzNormalizeFileStyle(f *testing.F) {
	for _, s := range []string{"a  \nb", "a \t\n\n  \n b  ", "\r\n a  \r\n", "  ", "a\n\v  \nb"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		for _, rule := range []trailingRule{keepLineBreaks, keepTrailing} {
			style := fileStyle{trailing: rule}
			got := normalizeFile(s, s, style)
			if a, b := Normalize(got), Normalize(s); a != b {
				t.Errorf("normalizeFile(%q) = %q, which differs from %q by more than kept spaces", s, got, b)
			}
			if again := normalizeFile(got, got, style); again != got {
				t.Errorf("not idempotent on %q: %q, then %q", s, got, again)
			}
		}
	})
}
