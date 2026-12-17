// Runs the tables of docs/spacing.md, which are the contract for the spacing
// around an emoji, through the scanner.

package demojify_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"

	demojify "github.com/nicholashoule/demojify-sanitize"
)

// spacingTables holds a checksum of the rows of each table, by heading. Rows of
// a released table must not change: add cases as a new table instead.
var spacingTables = map[string]string{
	"Cases in v1.4.0":          "8a303b9b2ebb4c85",
	"Markdown cases in v1.4.0": "83ff23b3e140a7f4",
}

type spacingCase struct{ before, fix, sub string }

// readSpacingTables parses the tables of docs/spacing.md by heading.
func readSpacingTables(t *testing.T) map[string][]spacingCase {
	t.Helper()
	data, err := os.ReadFile("docs/spacing.md")
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	cell := func(s string) string {
		s = strings.TrimSpace(s)
		if s == "(empty line)" {
			return ""
		}
		code, ok := strings.CutPrefix(s, "`")
		code, ok2 := strings.CutSuffix(code, "`")
		if !ok || !ok2 || code == "" {
			t.Fatalf("docs/spacing.md: cell %q is not code", s)
		}
		return strings.NewReplacer("\x00", "|", "<space>", " ", "<tab>", "\t").Replace(code)
	}
	tables := make(map[string][]spacingCase)
	rows := make(map[string]string)
	heading := ""
	for line := range strings.Lines(strings.ReplaceAll(string(data), "\r\n", "\n")) {
		line = strings.TrimSuffix(line, "\n")
		if h, ok := strings.CutPrefix(line, "## "); ok {
			heading = h
		}
		if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "| Before") {
			continue
		}
		cells := strings.Split(strings.ReplaceAll(line, `\|`, "\x00"), "|")
		if len(cells) != 5 {
			t.Fatalf("docs/spacing.md: %d columns, want 3: %s", len(cells)-2, line)
		}
		tables[heading] = append(tables[heading], spacingCase{cell(cells[1]), cell(cells[2]), cell(cells[3])})
		rows[heading] += line + "\n"
	}
	for heading := range tables {
		sum := sha256.Sum256([]byte(rows[heading]))
		if got := hex.EncodeToString(sum[:8]); got != spacingTables[heading] {
			t.Errorf("docs/spacing.md, %q: checksum %s, want %q. The rows of a released table must not change; "+
				"put new cases in a new table", heading, got, spacingTables[heading])
		}
	}
	if len(tables) != len(spacingTables) {
		t.Errorf("docs/spacing.md has %d tables, want %d", len(tables), len(spacingTables))
	}
	return tables
}

// TestSpacingExcerpt verifies that the short table in docs/cli.md repeats rows
// of docs/spacing.md.
func TestSpacingExcerpt(t *testing.T) {
	full, err := os.ReadFile("docs/spacing.md")
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	cli, err := os.ReadFile("docs/cli.md")
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	rows := 0
	for line := range strings.Lines(string(cli)) {
		if strings.HasPrefix(line, "| ") && strings.Contains(line, "<emoji>") {
			rows++
			if !strings.Contains(string(full), line) {
				t.Errorf("docs/cli.md has a row that docs/spacing.md does not: %s", line)
			}
		}
	}
	if rows == 0 {
		t.Error("docs/cli.md has no table of cases")
	}
}

// clean returns what a rewrite makes of content in a file with the given name.
func clean(t *testing.T, name, content string, cfg demojify.ScanConfig) string { //nolint:gocritic // hugeParam: mirrors ScanDir
	t.Helper()
	cfg.Root = t.TempDir()
	writeTempFile(t, cfg.Root, name, content)
	findings, err := demojify.ScanDir(cfg)
	if err != nil {
		t.Fatalf("ScanDir: %v", err)
	}
	if len(findings) == 0 {
		return content
	}
	return findings[0].Cleaned
}

func TestSpacing(t *testing.T) {
	const mapped, unmapped = "\u2705", "\U0001F99A"
	texts := demojify.DefaultReplacements()
	if texts[mapped] != "[PASS]" {
		t.Fatalf("the emoji for <emoji> is replaced by %q, want [PASS]", texts[mapped])
	}
	if text, ok := texts[unmapped]; ok {
		t.Fatalf("U+1F99A has the text %q; choose an emoji without one", text)
	}
	emoji := []string{
		mapped, unmapped,
		"\u26A0\uFE0F",                               // with a variation selector
		"\U0001F44D\U0001F3FD",                       // with a skin tone
		"\U0001F1FA\U0001F1F8",                       // a flag
		"\U0001F468\u200D\U0001F469\u200D\U0001F467", // a family
	}
	fix := demojify.SafeScanConfig()
	sub := demojify.SafeScanConfig()
	sub.Replacements = texts
	normalize := demojify.SafeScanConfig()
	normalize.Options.NormalizeWhitespace = true

	for heading, cases := range readSpacingTables(t) {
		name := "a.txt"
		if strings.HasPrefix(heading, "Markdown") {
			name = "a.md"
		}
		for _, c := range cases {
			t.Run(heading+"/"+c.before, func(t *testing.T) {
				// Between two other lines, which stay as they are.
				page := func(line string) string { return "x  y \n" + line + "\nz  \n" }
				check := func(what, content, want string, cfg demojify.ScanConfig) { //nolint:gocritic // hugeParam
					t.Helper()
					if got := clean(t, name, content, cfg); got != want {
						t.Errorf("%s: %q gives %q, want %q", what, content, got, want)
					}
				}
				with := func(e string) string { return strings.ReplaceAll(c.before, "<emoji>", e) }
				for _, e := range emoji {
					check("-fix", page(with(e)), page(c.fix), fix)
				}
				check("-sub", page(with(mapped)), page(c.sub), sub)
				check("-sub, no text for it", page(with(unmapped)), page(c.fix), sub)

				check("-fix, only line", with(mapped), c.fix, fix)
				check("-sub, only line", with(mapped), c.sub, sub)
				crlf := func(s string) string { return strings.ReplaceAll(page(s), "\n", "\r\n") }
				check("-fix, CRLF", crlf(with(mapped)), crlf(c.fix), fix)
				check("-sub, CRLF", crlf(with(mapped)), crlf(c.sub), sub)

				check("-fix twice", page(c.fix), page(c.fix), fix)
				check("-sub twice", page(c.sub), page(c.sub), sub)
				check("-normalize", page(with(mapped)), clean(t, name, page(c.fix), normalize), normalize)

				// A string keeps every space.
				if got, want := demojify.SanitizeSafe(with(mapped)), with(""); got != want {
					t.Errorf("SanitizeSafe(%q) = %q, want %q", with(mapped), got, want)
				}
			})
		}
	}
}
