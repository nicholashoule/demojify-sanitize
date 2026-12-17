// Whitespace normalization: Normalize and the per-line helpers
// (collapseLineSpaces, collapseInlineSpaces, tidyLine, tidyChangedLines)
// shared by sanitize.go and scan.go.
//
// Leading indentation is always preserved; only runs after the first
// non-whitespace byte collapse. Normalize converts CRLF and bare CR to LF and
// operates on the whole text in one pass; text it would not change is found
// by a byte scan (normalizedLines) and returned without allocating. The
// pre-v1.3.0 multi-pass form (a replacer and two regexps) is kept in
// normalize_internal_test.go as the oracle. tidyChangedLines is the lighter
// cleanup ScanDir uses when NormalizeWhitespace is off: both inputs must be
// LF-only, and only lines that differ from the original are touched.
//
// normalizeFile is Normalize for the content of a file, whose final line break
// and CRLF line endings it keeps; every function that reads a file uses it.

package demojify

import (
	"bytes"
	"strings"
)

// crlfReplacer normalizes Windows (CRLF) and old Mac (CR) line endings to
// Unix LF for the scanner's line comparison. CRLF is replaced before bare CR
// so that a sequence like \r\n is not double-converted.
var crlfReplacer = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// isHSpace reports a space or tab, the only bytes Normalize collapses.
func isHSpace(c byte) bool { return c == ' ' || c == '\t' }

// isNormalized reports whether [Normalize] would return s unchanged.
func isNormalized(s string) bool {
	return len(strings.TrimSpace(s)) == len(s) && normalizedLines(s)
}

// isNormalizedBytes is [isNormalized] for a byte slice.
func isNormalizedBytes(b []byte) bool {
	return len(bytes.TrimSpace(b)) == len(b) && normalizedLines(b)
}

// normalizedLines reports whether every line of s is already in the form
// Normalize writes: no carriage return, no tab and no run of two or more
// spaces after a line's first non-space byte, no space or tab before a line
// feed, and no three line feeds in a row. Each step of Normalize only removes
// bytes or rewrites one ('\r' to '\n', '\t' to ' ') that no later step
// restores, so Normalize(s) == s exactly when no step applies: these
// conditions plus the TrimSpace check in [isNormalized].
func normalizedLines[T string | []byte](s T) bool {
	inText := false // a non-space byte has been seen on this line
	newlines := 0
	for i := range len(s) {
		c := s[i]
		switch {
		case c == '\r':
			return false
		case c == '\n':
			if i > 0 && isHSpace(s[i-1]) {
				return false
			}
			if newlines++; newlines == 3 {
				return false
			}
			inText = false
			continue
		case isHSpace(c):
			if inText && (c == '\t' || (i+1 < len(s) && isHSpace(s[i+1]))) {
				return false
			}
		default:
			inText = true
		}
		newlines = 0
	}
	return true
}

// collapseLineSpaces collapses runs of 2+ spaces/tabs in a single line to one
// space, but only after the first non-whitespace character. Leading
// indentation is left untouched. All-whitespace lines are returned unchanged;
// callers handle their trailing whitespace separately.
func collapseLineSpaces(line string) string {
	// Find the first non-space, non-tab byte.
	firstNonWS := -1
	for j := 0; j < len(line); j++ {
		if line[j] != ' ' && line[j] != '\t' {
			firstNonWS = j
			break
		}
	}
	if firstNonWS < 0 {
		return line
	}
	// Preserve leading indentation; collapse runs in the remainder.
	prefix := line[:firstNonWS]
	rest := line[firstNonWS:]
	var b strings.Builder
	b.Grow(len(rest))
	inRun := false
	for j := 0; j < len(rest); j++ {
		ch := rest[j]
		if ch == ' ' || ch == '\t' {
			if !inRun {
				b.WriteByte(' ')
				inRun = true
			}
		} else {
			b.WriteByte(ch)
			inRun = false
		}
	}
	return prefix + b.String()
}

// collapseInlineSpaces applies [collapseLineSpaces] to every line of text.
// All-whitespace lines are left for trailingSpaceRE to handle.
func collapseInlineSpaces(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = collapseLineSpaces(line)
	}
	return strings.Join(lines, "\n")
}

// tidyLine collapses inline whitespace runs in line and trims its trailing
// spaces and tabs. It is the per-line cleanup applied to lines that emoji
// removal or substitution actually changed.
func tidyLine(line string) string {
	return strings.TrimRight(collapseLineSpaces(line), " \t")
}

// tidyChangedLines applies [tidyLine] only to the lines of cleaned that
// differ from the corresponding line of original, leaving every untouched
// line byte-for-byte identical. This keeps whitespace artifacts of emoji
// removal from surviving a fix pass while preserving column-aligned comments
// and tab alignment on lines the removal never touched.
//
// Both inputs must use bare-LF line endings. When the two inputs have a
// different line count -- possible only when a replacement value inserts or
// removes newlines -- per-line pairing is meaningless and every line of
// cleaned is tidied instead.
func tidyChangedLines(original, cleaned string) string {
	origLines := strings.Split(original, "\n")
	lines := strings.Split(cleaned, "\n")
	if len(origLines) != len(lines) {
		for i := range lines {
			lines[i] = tidyLine(lines[i])
		}
		return strings.Join(lines, "\n")
	}
	for i := range lines {
		if lines[i] != origLines[i] {
			lines[i] = tidyLine(lines[i])
		}
	}
	return strings.Join(lines, "\n")
}

// sanitizeFileText is [Sanitize] for the content of a file: normalization
// keeps the file's final line break and its line endings (see normalizeFile).
func sanitizeFileText(original string, opts Options) string {
	normalize := opts.NormalizeWhitespace
	opts.NormalizeWhitespace = false
	cleaned := Sanitize(original, opts)
	if normalize {
		cleaned = normalizeFile(original, cleaned)
	}
	return cleaned
}

// normalizeFile returns cleaned, the content of a file after emoji removal or
// substitution, normalized as by [Normalize] except that its last line keeps
// its line break, if it had one, and that the breaks stay CRLF when original,
// the content as read, is a CRLF file. A file of nothing but whitespace becomes
// empty.
func normalizeFile(original, cleaned string) string {
	// The usual case, a clean file: text that is normalized up to its final
	// line feed is returned without allocating.
	if body, ok := strings.CutSuffix(cleaned, "\n"); ok && cleaned == original && body != "" && isNormalized(body) {
		return cleaned
	}
	text := Normalize(cleaned)
	if text == "" {
		return ""
	}
	if end := strings.TrimRight(cleaned, " \t"); strings.HasSuffix(end, "\n") || strings.HasSuffix(end, "\r") {
		text += "\n"
	}
	if isCRLF(original) {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	return text
}

// isCRLF reports whether every line break in text is CRLF and there is at least
// one. A stray bare LF or CR makes a file mixed; mixed files are written with
// LF, so CRLF is never spread further than the file's own convention.
func isCRLF(text string) bool {
	return strings.Contains(text, "\r\n") &&
		!strings.ContainsAny(strings.ReplaceAll(text, "\r\n", ""), "\r\n")
}

// Normalize collapses redundant whitespace in text while preserving
// leading indentation on each line:
//   - CRLF (\r\n) and bare CR (\r) line endings are converted to LF (\n),
//   - consecutive horizontal spaces or tabs AFTER the first non-whitespace
//     character on a line are reduced to one space (indentation is kept),
//   - trailing whitespace before a newline is removed,
//   - three or more consecutive blank lines are collapsed to two.
//
// The returned string is trimmed of leading and trailing whitespace. Functions
// that read a file ([ScanDir], [ScanFile], [SanitizeFile], [FixDir]) keep its
// final line break and its CRLF line endings when they normalize it.
//
// Because leading indentation is preserved, Normalize is safe to use on
// Markdown files with nested lists and indented code blocks. However,
// inline runs of multiple spaces or tabs after the first non-whitespace
// character are collapsed to a single space, which breaks column-aligned
// comments and tabular formatting. Use a formatter such as gofmt to
// restore comment alignment in Go source files after normalizing.
//
// Text that is already normalized is returned as is, without allocating.
func Normalize(text string) string {
	if isNormalized(text) {
		return text
	}
	var b strings.Builder
	b.Grow(len(text))
	newlines := 0 // line feeds at the end of b: at most two are written
	for i := 0; ; {
		// The line is text[i:j]; its break is "\r\n", "\r" or "\n".
		j := i + strings.IndexAny(text[i:], "\r\n")
		if j < i {
			j = len(text)
		}
		line := text[i:j]
		// Trailing spaces and tabs go (the last line's are trimmed below
		// anyway); a line of nothing else is blank.
		end := len(line)
		for end > 0 && isHSpace(line[end-1]) {
			end--
		}
		if end > 0 {
			start := 0
			for isHSpace(line[start]) {
				start++
			}
			b.WriteString(line[:start]) // indentation is kept as written
			writeCollapsed(&b, line[start:end])
			newlines = 0
		}
		if j == len(text) {
			break
		}
		if newlines < 2 {
			b.WriteByte('\n')
			newlines++
		}
		i = j + 1
		if text[j] == '\r' && i < len(text) && text[i] == '\n' {
			i++
		}
	}
	return strings.TrimSpace(b.String())
}

// writeCollapsed writes s with each run of spaces and tabs as one space.
func writeCollapsed(b *strings.Builder, s string) {
	for {
		k := strings.IndexAny(s, " \t")
		if k < 0 {
			b.WriteString(s)
			return
		}
		b.WriteString(s[:k])
		b.WriteByte(' ')
		for k < len(s) && isHSpace(s[k]) {
			k++
		}
		s = s[k:]
	}
}
