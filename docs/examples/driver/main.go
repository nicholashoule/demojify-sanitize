// Command driver exercises the public API of demojify-sanitize the way a
// downstream consumer would: detection, removal, substitution, whitespace
// normalization, byte buffers, streams, JSON, single files and directory
// trees. Each step starts from the recommended configuration (SafeOptions,
// SafeScanConfig) and shows where the stable v1 defaults differ. Output is
// ASCII: emoji are printed as escapes.
//
// Run:
//
//	go run ./docs/examples/driver
//
// main_test.go runs the driver under go test, so it cannot drift from the
// API it demonstrates.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	demojify "github.com/nicholashoule/demojify-sanitize"
)

// hindi is "ksha" written with a Zero Width Joiner (U+200D) for its half
// form: ordinary text that the v1 default removal changes.
const hindi = "\u0915\u094D\u200D\u0937"

func main() {
	if err := run(os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "[FAIL]", err)
		os.Exit(1)
	}
}

// step is one demonstration; dir is an empty directory for its files.
type step struct {
	title string
	fn    func(p *printer, dir string) error
}

// printer writes to w and keeps the first write error, so the steps print
// freely and run reports a failed write once.
type printer struct {
	w   io.Writer
	err error
}

func (p *printer) printf(format string, args ...any) {
	if p.err == nil {
		_, p.err = fmt.Fprintf(p.w, format, args...)
	}
}

func (p *printer) println(args ...any) {
	if p.err == nil {
		_, p.err = fmt.Fprintln(p.w, args...)
	}
}

// run prints every step to w. Files live under one temporary directory that
// is removed when run returns, whether it succeeds or fails.
func run(w io.Writer) error {
	root, err := os.MkdirTemp("", "demojify-driver-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	p := &printer{w: w}

	steps := []step{
		{"Detection", detect},
		{"Cleaning text", cleanText},
		{"Allow lists", allowLists},
		{"Metrics", metrics},
		{"Substitution", substitute},
		{"Byte buffers", byteBuffers},
		{"Streams and JSON", streamsAndJSON},
		{"Single files", singleFiles},
		{"Directory trees", directoryTrees},
	}
	for i, s := range steps {
		dir := filepath.Join(root, fmt.Sprintf("step%02d", i+1))
		if err := os.Mkdir(dir, 0o755); err != nil {
			return err
		}
		p.printf("=== %s ===\n", s.title)
		if err := s.fn(p, dir); err != nil {
			return fmt.Errorf("%s: %w", s.title, err)
		}
		p.println()
		if p.err != nil {
			return p.err
		}
	}
	p.printf("emoji ranges checked against Unicode %s\n", demojify.UnicodeVersion)
	p.println("[PASS] driver completed successfully")
	return p.err
}

// show prints a labeled string with non-ASCII characters escaped.
func show(p *printer, label, s string) {
	p.printf("  %-36s %+q\n", label+":", s)
}

// writeFile writes content to dir/name, creating parent directories.
func writeFile(dir, name, content string) (string, error) {
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, []byte(content), 0o644)
}

// detect: ContainsEmoji follows the v1 rules, so the joiner in Indic text
// counts; ContainsEmojiWith under SafeOptions asks what would be removed.
func detect(p *printer, _ string) error {
	safe := demojify.SafeOptions()
	for _, s := range []string{"\u2705 build passed", "plain text only", hindi} {
		p.printf("  %-22s ContainsEmoji=%-5v ContainsEmojiWith(safe)=%v\n",
			fmt.Sprintf("%+q", s), demojify.ContainsEmoji(s), demojify.ContainsEmojiWith(s, safe))
	}
	return nil
}

// cleanText compares the recommended path with the v1 defaults.
func cleanText(p *printer, _ string) error {
	in := "\U0001F680 Deploy complete!   " + hindi + "\n\n\n\nCheck the logs \U0001F4CA"
	normalized := demojify.SafeOptions()
	normalized.NormalizeWhitespace = true
	show(p, "input", in)
	show(p, "SanitizeSafe (recommended)", demojify.SanitizeSafe(in))
	show(p, "SafeOptions + NormalizeWhitespace", demojify.Sanitize(in, normalized))
	show(p, "DefaultOptions (v1, drops the ZWJ)", demojify.Sanitize(in, demojify.DefaultOptions()))
	show(p, "Demojify (v1, drops the ZWJ)", demojify.Demojify(in))
	show(p, "Normalize only", demojify.Normalize(in))
	show(p, "zero Options (passes through)", demojify.Sanitize(in, demojify.Options{}))
	return nil
}

// allowLists keeps chosen codepoints: whole ranges, or exact sequences.
// The legal signs need no allow list; only their selector goes.
func allowLists(p *printer, _ string) error {
	in := "\u2713 check \u2699\uFE0F gear \U0001F680 launch \U0001F600 smile \u00A9\uFE0F 2026"
	tech := demojify.SafeOptions()
	tech.AllowedRanges = demojify.TechnicalSymbolRanges()
	rocket := demojify.SafeOptions()
	rocket.AllowedEmojis = []string{"\U0001F680"}
	show(p, "input", in)
	show(p, "AllowedRanges: technical symbols", demojify.Sanitize(in, tech))
	show(p, "AllowedEmojis: rocket", demojify.Sanitize(in, rocket))
	return nil
}

// metrics reports what removal would cost or save.
func metrics(p *printer, _ string) error {
	in := "\u2705 pass \u274C fail \U0001F680 deploy"
	r := demojify.SanitizeReport(in, demojify.SafeOptions())
	p.printf("  CountEmoji=%d BytesSaved=%d\n", demojify.CountEmoji(in), demojify.BytesSaved(in))
	p.printf("  SanitizeReport: cleaned=%+q emoji_removed=%d bytes_saved=%d\n",
		r.Cleaned, r.EmojiRemoved, r.BytesSaved)
	return nil
}

// substitute maps emoji to text tokens and strips the unmapped rest.
func substitute(p *printer, _ string) error {
	repl := demojify.DefaultReplacements()
	in := "\u2705 tests passed, \u274C build failed, \u26A0\uFE0F review, \U0001F600 smile"
	_, n := demojify.ReplaceCount(in, repl)
	show(p, "Replace", demojify.Replace(in, repl))
	p.printf("  ReplaceCount: %d substitution(s) and removal(s)\n", n)
	p.printf("  FindAll:       %+q\n", demojify.FindAll(in))
	p.printf("  FindAllMapped: %+q (the smile has no entry: Replace strips it)\n",
		demojify.FindAllMapped(in, repl))
	return nil
}

// byteBuffers cleans raw buffers without converting clean ones.
func byteBuffers(p *printer, _ string) error {
	safe := demojify.SafeOptions()
	clean := []byte("no emoji in this buffer")
	out := demojify.SanitizeBytes(clean, safe)
	p.printf("  clean buffer returned as is (no copy): %v\n", &out[0] == &clean[0])
	dirty := []byte("payload \U0001F680 sent")
	p.printf("  ContainsEmojiBytes=%v SanitizeBytes=%+q\n",
		demojify.ContainsEmojiBytes(dirty, safe), demojify.SanitizeBytes(dirty, safe))
	return nil
}

// streamsAndJSON cleans a stream line by line, and JSON string values only.
func streamsAndJSON(p *printer, _ string) error {
	safe := demojify.SafeOptions()
	var out bytes.Buffer
	stream := strings.NewReader("\U0001F680 line one\n\u2705 line two\n")
	if err := demojify.SanitizeReader(stream, &out, safe); err != nil {
		return err
	}
	p.printf("  SanitizeReader: %+q\n", out.String())
	js, err := demojify.SanitizeJSON([]byte("{\"msg\":\"\u2705 ok\",\"count\":42,\"nested\":{\"t\":\"\U0001F680 go\"}}"), safe)
	if err != nil {
		return err
	}
	p.printf("  SanitizeJSON:   %s\n", js)
	return nil
}

// singleFiles checks, rewrites and substitutes one file at a time, and
// shows a stale finding refused instead of overwriting a newer edit.
func singleFiles(p *printer, dir string) error {
	safe := demojify.SafeOptions()
	path, err := writeFile(dir, "report.md", "status \u2705 all good\n")
	if err != nil {
		return err
	}
	f, err := demojify.ScanFile(path, safe)
	if err != nil {
		return err
	}
	if f == nil {
		return errors.New("ScanFile found nothing to clean")
	}
	p.printf("  ScanFile: has_emoji=%v cleaned=%+q\n", f.HasEmoji, f.Cleaned)

	if _, err := writeFile(dir, "report.md", "status \u2705 edited meanwhile\n"); err != nil {
		return err
	}
	_, err = demojify.WriteFinding(path, *f)
	p.printf("  WriteFinding after an edit: ErrFileChanged=%v\n", errors.Is(err, demojify.ErrFileChanged))

	changed, err := demojify.SanitizeFile(path, safe)
	if err != nil {
		return err
	}
	again, err := demojify.SanitizeFile(path, safe)
	if err != nil {
		return err
	}
	p.printf("  SanitizeFile: changed=%v, re-run changed=%v\n", changed, again)

	repl := demojify.DefaultReplacements()
	notes, err := writeFile(dir, "notes.md", "\u26A0\uFE0F careful\nfix \U0001F41B here\n")
	if err != nil {
		return err
	}
	matches, err := demojify.FindMatchesInFile(notes, repl)
	if err != nil {
		return err
	}
	for _, m := range matches {
		p.printf("  FindMatchesInFile: line %d col %d %+q -> %q\n", m.Line, m.Column, m.Sequence, m.Replacement)
	}
	n, err := demojify.ReplaceFile(notes, repl)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(notes)
	if err != nil {
		return err
	}
	p.printf("  ReplaceFile: %d substitution(s), now %+q\n", n, data)
	return nil
}

// directoryTrees audits a tree, fixes it while streaming findings, and
// checks the result.
func directoryTrees(p *printer, dir string) error {
	for _, f := range []struct{ name, content string }{
		{"status.md", "\u2705 All tests passed\n"},
		{"clean.txt", "No emoji here\n"},
		{"docs/deploy.md", "\U0001F680 deployed   to prod\n"},
	} {
		if _, err := writeFile(dir, f.name, f.content); err != nil {
			return err
		}
	}
	cfg := demojify.SafeScanConfig()
	cfg.Root = dir
	cfg.CollectMatches = true
	cfg.Replacements = demojify.DefaultReplacements()

	findings, err := demojify.ScanDir(cfg)
	if err != nil {
		return err
	}
	p.printf("  ScanDir: %d file(s) with findings\n", len(findings))
	for _, f := range findings {
		for _, m := range f.Matches {
			p.printf("    %s:%d:%d %+q -> %q\n", f.Path, m.Line, m.Column, m.Sequence, m.Replacement)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// ScanDirFunc hands over each finding as its file is scanned; writing it
	// back at once means findings never accumulate, however large the tree.
	fixed := 0
	err = demojify.ScanDirFunc(ctx, cfg, func(f demojify.Finding) error {
		changed, err := demojify.WriteFinding(filepath.Join(cfg.Root, filepath.FromSlash(f.Path)), f)
		if changed {
			fixed++
		}
		return err
	})
	if err != nil {
		return err
	}
	p.printf("  ScanDirFunc + WriteFinding: fixed %d file(s)\n", fixed)

	left, err := demojify.ScanDirContext(ctx, cfg)
	if err != nil {
		return err
	}
	p.printf("  ScanDirContext after the fix: %d finding(s)\n", len(left))

	// FixDir scans and writes back in one call.
	if _, err := writeFile(dir, "status.md", "\u274C failing again\n"); err != nil {
		return err
	}
	nFixed, nClean, err := demojify.FixDir(dir, cfg)
	if err != nil {
		return err
	}
	p.printf("  FixDir: fixed=%d clean=%d\n", nFixed, nClean)
	return nil
}
