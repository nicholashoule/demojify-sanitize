// Spacing left by an emoji that is removed from a file or replaced by text.
// closeGaps tidies only the spaces that touch the place; docs/spacing.md has the
// rules and every case, and spacing_test.go runs that page.
//
// Functions that take a string do not come here: they leave whitespace alone.

package demojify

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// edit is a place in a cleaned text where an emoji was: text[start:end] is what
// replaced it, and is empty when removed is set.
type edit struct {
	start, end int
	removed    bool
}

// addRemoval records that something was removed at pos.
func addRemoval(edits []edit, pos int) []edit {
	if n := len(edits); n > 0 && edits[n-1].removed && edits[n-1].start == pos {
		return edits // the next codepoint of one emoji, or of a run of them
	}
	return append(edits, edit{start: pos, end: pos, removed: true})
}

// addReplacement records that text[start:end] replaced something. A token that
// [emitToken] merged into the one before it added nothing, and took the space
// between them: end is then at most start.
func addReplacement(edits []edit, start, end int, removed bool) []edit {
	if removed {
		return addRemoval(edits, start)
	}
	if end > start {
		return append(edits, edit{start: start, end: end})
	}
	// The two tokens are one now. What was between them is gone, and an edit
	// that reached into it ends where the text does.
	n := len(edits)
	for n > 0 && edits[n-1].start >= end {
		n--
	}
	if edits = edits[:n]; n > 0 && edits[n-1].end >= end {
		edits[n-1].end = end
		return edits
	}
	return append(edits, edit{start: end, end: end})
}

// removeEmojiEdits is [removeEmoji] that also returns where it removed.
func removeEmojiEdits(text string, opts Options) (string, []edit) {
	if indexEmoji(text) < 0 {
		return text, nil
	}
	protected := allowedSpans(text, opts.AllowedEmojis)
	var edits []edit
	removed := 0 // bytes removed so far
	cleaned := removeEmojiWhere(text, func(text string, start, end int, r rune) bool {
		if keptByOptions(start, r, opts.AllowedRanges, protected) ||
			(opts.ScriptAware && keepInScript(text, start, end, r)) {
			return false
		}
		edits = addRemoval(edits, start-removed)
		removed += end - start
		return true
	})
	return cleaned, edits
}

// isBlank reports whether c is a space or tab, and isBreak a line break.
func isBlank(c byte) bool { return c == ' ' || c == '\t' }
func isBreak(c byte) bool { return c == '\n' || c == '\r' }

// closeGaps returns text with the spacing at edits tidied. edits are in order
// and do not overlap.
func closeGaps(text string, edits []edit, style fileStyle) string {
	if len(edits) == 0 {
		return text
	}
	var b strings.Builder
	b.Grow(len(text))
	last := 0 // text[:last] is dealt with
	lineEnd := -1
	var marks pairedMarks
	for i := 0; i < len(edits); {
		e := edits[i]
		if e.start > lineEnd { // the first edit on its line
			lineStart := 1 + strings.LastIndexAny(text[:e.start], "\r\n")
			lineEnd = len(text)
			if n := strings.IndexAny(text[e.end:], "\r\n"); n >= 0 {
				lineEnd = e.end + n
			}
			marks = pairedMarks{pos: lineStart}
		}
		from := e.start
		for from > last && isBlank(text[from-1]) {
			from--
		}
		b.WriteString(text[last:from])
		marks.advance(text, from)

		// Removals with nothing but spaces between them are one gap.
		gap := gap{before: text[from:e.start]}
		for i++; e.removed && i < len(edits) && edits[i].removed && blankOnly(text[e.end:edits[i].start]); i++ {
			gap.between = gap.between || edits[i].start > e.end
			e.end = edits[i].end
		}
		to, limit := e.end, len(text)
		if i < len(edits) {
			limit = edits[i].start
		}
		for to < limit && isBlank(text[to]) {
			to++
		}
		gap.after = text[e.end:to]
		atStart := from == 0 || isBreak(text[from-1])

		switch {
		case !e.removed:
			if atStart {
				b.WriteString(gap.before)
			} else {
				b.WriteString(oneSpace(gap.before))
			}
			b.WriteString(text[e.start:e.end])
			switch {
			case i < len(edits) && edits[i].start == to:
				to = e.end // the next edit deals with the spaces
			case to < lineEnd:
				b.WriteString(oneSpace(gap.after))
			default:
				b.WriteString(style.kept(gap.after))
			}
		case to == lineEnd:
			if !atStart {
				b.WriteString(style.kept(gap.after))
			}
		case atStart:
			b.WriteString(gap.before)
		default:
			b.WriteString(gap.join(marks.opens(text, from), marks.closes(text, to)))
		}
		last = to

		// After the last edit on a line, trim the end of the line.
		if last < lineEnd && (i == len(edits) || edits[i].start > lineEnd) {
			end := lineEnd
			for end > last && isBlank(text[end-1]) {
				end--
			}
			b.WriteString(text[last:end])
			b.WriteString(style.kept(text[end:lineEnd]))
			last = lineEnd
		}
	}
	b.WriteString(text[last:])
	return b.String()
}

func blankOnly(s string) bool { return strings.Trim(s, " \t") == "" }

// oneSpace returns a run of spaces as one. Tabs separate columns and stay.
func oneSpace(run string) string {
	if run == "" || strings.Contains(run, "\t") {
		return run
	}
	return " "
}

// gap is the spacing around one or more removed emoji inside a line.
type gap struct {
	before, after string
	between       bool // there was a space between two of them
}

// join returns what stays of the gap. opened says that an opening quote or
// bracket stands before it, closed that a closing one or punctuation follows.
func (g gap) join(opened, closed bool) string {
	before, after := oneSpace(g.before), oneSpace(g.after)
	switch {
	case before == " " && after == " ":
		return " "
	case before != "" && after != "": // a tab on one side or both
		return strings.Trim(before, " ") + strings.Trim(after, " ")
	case before == " " && closed, after == " " && opened:
		return ""
	case before == "" && after == "":
		if g.between && !opened && !closed {
			return " "
		}
		return ""
	default:
		return before + after
	}
}

// pairedMarks counts, along one line, the marks that look the same when they
// open and when they close: an odd count means that one is open. Quotes are
// counted one by one, those after a backslash apart, and Markdown emphasis and
// code marks by run.
type pairedMarks struct {
	pos   int // the line is counted up to here
	count [2][128]int
}

// advance counts the marks in text up to end. Every byte of a line is read once.
func (m *pairedMarks) advance(text string, end int) {
	for ; m.pos < end; m.pos++ {
		switch c := text[m.pos]; c {
		case '"', '\'':
			m.count[m.escaped(text, m.pos)][c]++
		case '*', '_', '~', '`':
			if m.pos == 0 || text[m.pos-1] != c {
				m.count[0][c]++
			}
		}
	}
}

// escaped returns 1 when a backslash stands before text[i], else 0.
func (m *pairedMarks) escaped(text string, i int) int {
	if i > 0 && text[i-1] == '\\' {
		return 1
	}
	return 0
}

// opens reports whether the text before pos ends in something that a space does
// not follow: an opening bracket or quote, a tag, or an escaped line break or
// tab in a string.
func (m *pairedMarks) opens(text string, pos int) bool {
	r, size := utf8.DecodeLastRuneInString(text[:pos])
	switch r {
	case '(', '[', '{', '>':
		return true
	case '"', '\'', '*', '_', '~', '`':
		return m.count[m.escaped(text, pos-1)][r]%2 == 1
	case 'n', 'r', 't':
		return strings.HasSuffix(text[:pos-size], `\`)
	}
	return unicode.In(r, unicode.Ps, unicode.Pi)
}

// closes reports whether the text at pos starts with something that a space
// does not precede: punctuation, a closing bracket or quote, a closing tag, or
// an escaped line break or tab in a string.
func (m *pairedMarks) closes(text string, pos int) bool {
	r, size := utf8.DecodeRuneInString(text[pos:])
	rest := text[pos+size:]
	switch r {
	case ')', ']', '}', ',', ';', '!', '?':
		return true
	case '.', ':': // but not in .env or :8080
		next, _ := utf8.DecodeRuneInString(rest)
		return rest == "" || (!unicode.IsLetter(next) && !unicode.IsDigit(next))
	case '"', '\'', '*', '_', '~', '`':
		return m.count[0][r]%2 == 1
	case '<':
		return strings.HasPrefix(rest, "/")
	case '\\':
		if rest != "" && (rest[0] == '"' || rest[0] == '\'') {
			return m.count[1][rest[0]]%2 == 1
		}
		return rest != "" && strings.IndexByte("nrt", rest[0]) >= 0
	case '\u3001', '\u3002', '\uff01', '\uff0c', '\uff0e', '\uff1a', '\uff1b', '\uff1f': // CJK punctuation
		return true
	}
	return unicode.In(r, unicode.Pe, unicode.Pf)
}
