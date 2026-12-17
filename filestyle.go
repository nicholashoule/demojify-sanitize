// The whitespace rules for rewriting one file: what the file keeps as it is. For
// the demojify command, which follows a project's .editorconfig, fileStyle also
// says what that asks for; the exported functions never read one.
// sanitizeFileText, normalizeFile and tidyChangedLines follow the style.
//
// A style decides how a file is rewritten, never whether it is a finding.

package demojify

import (
	"path/filepath"
	"strings"
	"unicode"

	"github.com/nicholashoule/demojify-sanitize/internal/editorconfig"
)

// trailingRule says which spaces and tabs at the end of a line stay.
type trailingRule int

const (
	trimTrailing   trailingRule = iota // none
	keepLineBreaks                     // two or more spaces, a line break in Markdown
	keepTrailing                       // all
)

// fileStyle is the whitespace style of a file. The zero value trims the ends of
// lines and keeps the file's line endings and final newline as they are.
type fileStyle struct {
	trailing trailingRule
	// eol is the line ending to write; empty keeps the file's own.
	eol string
	// finalNewline adds a missing final newline.
	finalNewline bool
}

// styleOf returns the style for the file at path. configs is nil unless the
// caller is the demojify command; only the name of path counts then.
func styleOf(path string, configs *editorconfig.Files) fileStyle {
	var style fileStyle
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown":
		style.trailing = keepLineBreaks
	}
	if configs == nil {
		return style
	}
	props := configs.Props(path)
	switch props.TrimTrailingWhitespace {
	case "true":
		style.trailing = trimTrailing
	case "false":
		style.trailing = keepTrailing
	}
	switch props.EndOfLine {
	case "lf":
		style.eol = "\n"
	case "crlf":
		style.eol = "\r\n"
	case "cr":
		style.eol = "\r"
	}
	// "false" is not taken as a request to remove a newline that is there.
	style.finalNewline = props.InsertFinalNewline == "true"
	return style
}

// kept returns the spaces and tabs at the end of line that the style keeps.
func (s fileStyle) kept(line string) string {
	end := line[len(strings.TrimRight(line, " \t")):]
	if s.trailing == keepTrailing || (s.trailing == keepLineBreaks && strings.HasSuffix(end, "  ")) {
		return end
	}
	return ""
}

// sanitizeFileText is [Sanitize] for original, the content of the file at path:
// normalization follows the file's style.
func sanitizeFileText(path, original string, opts Options) string {
	normalize := opts.NormalizeWhitespace
	opts.NormalizeWhitespace = false
	cleaned := Sanitize(original, opts)
	if normalize {
		cleaned = normalizeFile(original, cleaned, styleOf(path, nil))
	}
	return cleaned
}

// normalizeFile returns cleaned, the content of a file after emoji removal or
// substitution, normalized as by [Normalize] except for what style keeps or
// asks for. With the zero style, the last line keeps its line break, if it had
// one, and the breaks stay CRLF when original, the content as read, is a CRLF
// file. A file of nothing but whitespace becomes empty.
func normalizeFile(original, cleaned string, style fileStyle) string {
	// The usual case, a clean file: text that is normalized up to its final
	// line feed is returned without allocating.
	if body, ok := strings.CutSuffix(cleaned, "\n"); ok && cleaned == original && body != "" &&
		(style.eol == "" || style.eol == "\n") && isNormalized(body) {
		return cleaned
	}
	var text string
	if style.trailing == trimTrailing {
		text = Normalize(cleaned)
	} else {
		text = normalizeKeeping(original, cleaned, style)
	}
	if text == "" {
		return ""
	}
	end := strings.TrimRight(cleaned, " \t")
	if style.finalNewline || strings.HasSuffix(end, "\n") || strings.HasSuffix(end, "\r") {
		text += "\n"
	}
	eol := style.eol
	if eol == "" && isCRLF(original) {
		eol = "\r\n"
	}
	if eol != "" && eol != "\n" {
		text = strings.ReplaceAll(text, "\n", eol)
	}
	return text
}

// normalizeKeeping is [Normalize] for a style that keeps spaces at the end of
// lines.
func normalizeKeeping(original, cleaned string, style fileStyle) string {
	original, cleaned = crlfReplacer.Replace(original), crlfReplacer.Replace(cleaned)
	if cleaned != original {
		// Trim what the removal left at the end of a line before keeping the
		// rest: "done <emoji>" does not end in a space the author wrote.
		cleaned = tidyChangedLines(original, cleaned, style)
	}
	var lines []string
	blank, blanks := "", 0
	for line := range strings.SplitSeq(cleaned, "\n") {
		if strings.Trim(line, " \t") == "" {
			if blanks++; blanks == 1 {
				blank = style.kept(line)
			}
			continue
		}
		if blanks > 0 && len(lines) > 0 {
			lines = append(lines, blank)
		}
		blanks = 0
		lines = append(lines, tidyLine(line)+style.kept(line))
	}
	return strings.TrimLeftFunc(strings.Join(lines, "\n"), unicode.IsSpace)
}

// isCRLF reports whether every line break in text is CRLF and there is at least
// one. A stray bare LF or CR makes a file mixed; mixed files are written with
// LF, so CRLF is never spread further than the file's own convention.
func isCRLF(text string) bool {
	return strings.Contains(text, "\r\n") &&
		!strings.ContainsAny(strings.ReplaceAll(text, "\r\n", ""), "\r\n")
}
