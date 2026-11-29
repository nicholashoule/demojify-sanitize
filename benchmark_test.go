// Benchmarks for every public entry point on small inputs and on generated
// Markdown of several sizes (largeSizes) to catch throughput regressions.

package demojify_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	demojify "github.com/nicholashoule/demojify-sanitize"
)

// benchInput builds a string with n emoji interspersed in plain text.
func benchInput(n int) string {
	var b strings.Builder
	for range n {
		b.WriteString("build step ")
		b.WriteString("\u2705 passed, deploy \U0001F680 done, check \U0001F4CA report\n")
	}
	return b.String()
}

// buildLargeMarkdown generates a realistic Markdown document of approximately
// the requested byte size. The output mixes headers, prose paragraphs, fenced
// code blocks, tables, bullet lists, links, and scattered emoji -- including
// ZWJ sequences, variation selectors, and skin-tone modifiers -- to simulate
// a complex, real-world document that the library must process efficiently.
func buildLargeMarkdown(targetBytes int) string {
	// Reusable fragments that appear in real Markdown documents.
	const header = "# Project Status Report\n\n"
	const subheader = "## Section %d: Feature Update\n\n"
	const prose = "The deployment pipeline completed successfully and all integration " +
		"tests passed on the staging environment. Performance metrics remain within " +
		"acceptable thresholds across all monitored endpoints. The team reviewed the " +
		"architecture decision records and agreed on the proposed changes to the " +
		"caching layer.\n\n"
	const proseEmoji = "Status: \u2705 passing | Build: \U0001F680 deployed | " +
		"Coverage: \U0001F4CA 94% | Alerts: \u26A0\uFE0F none | " +
		"Review: \U0001F44D\U0001F3FD approved | " + // skin-tone modifier
		"Team: \U0001F468\u200D\U0001F4BB\u200D\U0001F469\u200D\U0001F4BB pair | " + // ZWJ
		"Flag: \U0001F1FA\U0001F1F8 | " + // flag sequence
		"Heart: \u2764\uFE0F\u200D\U0001F525\n\n" // variation selector + ZWJ
	const codeBlock = "```go\nfunc process(ctx context.Context, items []Item) error {\n" +
		"\tfor _, item := range items {\n" +
		"\t\tif err := validate(item); err != nil {\n" +
		"\t\t\treturn fmt.Errorf(\"validate %s: %w\", item.ID, err)\n" +
		"\t\t}\n" +
		"\t}\n" +
		"\treturn nil\n}\n```\n\n"
	const table = "| Metric | Value | Status |\n" +
		"|--------|-------|--------|\n" +
		"| Latency p99 | 142ms | \u2705 |\n" +
		"| Error rate | 0.02% | \u2705 |\n" +
		"| Throughput | 12,400 req/s | \U0001F680 |\n" +
		"| Memory | 1.2 GiB | \u26A0\uFE0F |\n\n"
	const bulletList = "- Refactored the authentication middleware \U0001F512\n" +
		"- Added retry logic with exponential backoff \u23F3\n" +
		"- Updated API documentation for v2 endpoints \U0001F4DD\n" +
		"- Resolved flaky test in CI \U0001F527\n" +
		"- Deployed canary to 5% of traffic \U0001F6A6\n\n"
	const link = "[Architecture Decision Records](https://example.com/adr) | " +
		"[Runbook](https://example.com/runbook) | " +
		"[Dashboard](https://example.com/dashboard)\n\n"
	const whitespaceMessy = "Some   text   with   extra   spaces   scattered   " +
		"throughout   the   document.\n\n\n\n" +
		"And   multiple   blank   lines   above.\n\n"

	var b strings.Builder
	b.Grow(targetBytes + 4096) // pre-allocate to reduce resizing
	b.WriteString(header)
	section := 0
	for b.Len() < targetBytes {
		section++
		fmt.Fprintf(&b, subheader, section)
		b.WriteString(prose)
		b.WriteString(proseEmoji)
		b.WriteString(codeBlock)
		b.WriteString(table)
		b.WriteString(bulletList)
		b.WriteString(link)
		b.WriteString(whitespaceMessy)
	}
	return b.String()
}

// largeSizes defines the document sizes used by scaled benchmarks.
// Each entry is a human-readable label paired with a target byte count.
var largeSizes = []struct {
	name  string
	bytes int
}{
	{"10KB", 10 * 1024},
	{"100KB", 100 * 1024},
	{"1MB", 1024 * 1024},
}

// ---------- Original benchmarks (unchanged) ----------

func BenchmarkDemojify(b *testing.B) {
	input := benchInput(100)
	for b.Loop() {
		demojify.Demojify(input)
	}
}

func BenchmarkContainsEmoji(b *testing.B) {
	input := benchInput(100)
	for b.Loop() {
		demojify.ContainsEmoji(input)
	}
}

func BenchmarkNormalize(b *testing.B) {
	input := strings.Repeat("Hello   World  \n\n\n\nMore text  here\n", 100)
	for b.Loop() {
		demojify.Normalize(input)
	}
}

func BenchmarkReplace(b *testing.B) {
	input := benchInput(100)
	repl := demojify.DefaultReplacements()
	for b.Loop() {
		demojify.Replace(input, repl)
	}
}

func BenchmarkReplaceCount(b *testing.B) {
	input := benchInput(100)
	repl := demojify.DefaultReplacements()
	for b.Loop() {
		demojify.ReplaceCount(input, repl)
	}
}

func BenchmarkSanitize(b *testing.B) {
	input := benchInput(100)
	opts := demojify.DefaultOptions()
	for b.Loop() {
		demojify.Sanitize(input, opts)
	}
}

func BenchmarkScanDir(b *testing.B) {
	dir := b.TempDir()
	// Create 10 files with emoji content.
	for i := range 10 {
		name := "file" + strings.Repeat("x", i) + ".md"
		content := benchInput(10)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			b.Fatalf("write %s: %v", name, err)
		}
	}
	cfg := demojify.DefaultScanConfig()
	cfg.Root = dir
	cfg.ExemptSuffixes = nil // don't skip anything
	for b.Loop() {
		_, err := demojify.ScanDir(cfg)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFindAll(b *testing.B) {
	input := benchInput(100)
	for b.Loop() {
		demojify.FindAll(input)
	}
}

// ---------- Large-document benchmarks ----------
//
// Each benchmark generates a realistic Markdown document at multiple sizes
// (10 KB, 100 KB, 1 MB) and reports bytes-per-op so throughput can be
// compared across runs.

func BenchmarkLargeDemojify(b *testing.B) {
	for _, sz := range largeSizes {
		input := buildLargeMarkdown(sz.bytes)
		b.Run(sz.name, func(b *testing.B) {
			b.SetBytes(int64(len(input)))
			b.ReportAllocs()
			for b.Loop() {
				demojify.Demojify(input)
			}
		})
	}
}

func BenchmarkLargeContainsEmoji(b *testing.B) {
	for _, sz := range largeSizes {
		input := buildLargeMarkdown(sz.bytes)
		b.Run(sz.name, func(b *testing.B) {
			b.SetBytes(int64(len(input)))
			b.ReportAllocs()
			for b.Loop() {
				demojify.ContainsEmoji(input)
			}
		})
	}
}

func BenchmarkLargeNormalize(b *testing.B) {
	for _, sz := range largeSizes {
		input := buildLargeMarkdown(sz.bytes)
		b.Run(sz.name, func(b *testing.B) {
			b.SetBytes(int64(len(input)))
			b.ReportAllocs()
			for b.Loop() {
				demojify.Normalize(input)
			}
		})
	}
}

func BenchmarkLargeReplace(b *testing.B) {
	repl := demojify.DefaultReplacements()
	for _, sz := range largeSizes {
		input := buildLargeMarkdown(sz.bytes)
		b.Run(sz.name, func(b *testing.B) {
			b.SetBytes(int64(len(input)))
			b.ReportAllocs()
			for b.Loop() {
				demojify.Replace(input, repl)
			}
		})
	}
}

func BenchmarkLargeReplaceCount(b *testing.B) {
	repl := demojify.DefaultReplacements()
	for _, sz := range largeSizes {
		input := buildLargeMarkdown(sz.bytes)
		b.Run(sz.name, func(b *testing.B) {
			b.SetBytes(int64(len(input)))
			b.ReportAllocs()
			for b.Loop() {
				demojify.ReplaceCount(input, repl)
			}
		})
	}
}

func BenchmarkLargeSanitize(b *testing.B) {
	opts := demojify.DefaultOptions()
	for _, sz := range largeSizes {
		input := buildLargeMarkdown(sz.bytes)
		b.Run(sz.name, func(b *testing.B) {
			b.SetBytes(int64(len(input)))
			b.ReportAllocs()
			for b.Loop() {
				demojify.Sanitize(input, opts)
			}
		})
	}
}

func BenchmarkLargeFindAll(b *testing.B) {
	for _, sz := range largeSizes {
		input := buildLargeMarkdown(sz.bytes)
		b.Run(sz.name, func(b *testing.B) {
			b.SetBytes(int64(len(input)))
			b.ReportAllocs()
			for b.Loop() {
				demojify.FindAll(input)
			}
		})
	}
}

func BenchmarkLargeFindAllMapped(b *testing.B) {
	repl := demojify.DefaultReplacements()
	for _, sz := range largeSizes {
		input := buildLargeMarkdown(sz.bytes)
		b.Run(sz.name, func(b *testing.B) {
			b.SetBytes(int64(len(input)))
			b.ReportAllocs()
			for b.Loop() {
				demojify.FindAllMapped(input, repl)
			}
		})
	}
}

// BenchmarkLargeScanDir creates a directory tree of large Markdown files and
// benchmarks the full scan pipeline at different total-data sizes.
func BenchmarkLargeScanDir(b *testing.B) {
	for _, sz := range largeSizes {
		b.Run(sz.name, func(b *testing.B) {
			dir := b.TempDir()
			// Distribute the target size across 5 files to simulate a
			// realistic directory with multiple documents.
			const fileCount = 5
			perFile := sz.bytes / fileCount
			totalWritten := 0
			for i := range fileCount {
				content := buildLargeMarkdown(perFile)
				totalWritten += len(content)
				name := fmt.Sprintf("doc_%02d.md", i)
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
					b.Fatalf("write %s: %v", name, err)
				}
			}
			cfg := demojify.DefaultScanConfig()
			cfg.Root = dir
			cfg.ExemptSuffixes = nil
			b.SetBytes(int64(totalWritten))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := demojify.ScanDir(cfg); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkLargeScanFile benchmarks scanning a single large file.
func BenchmarkLargeScanFile(b *testing.B) {
	opts := demojify.DefaultOptions()
	for _, sz := range largeSizes {
		b.Run(sz.name, func(b *testing.B) {
			dir := b.TempDir()
			content := buildLargeMarkdown(sz.bytes)
			path := filepath.Join(dir, "large.md")
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				b.Fatalf("write: %v", err)
			}
			b.SetBytes(int64(len(content)))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := demojify.ScanFile(path, opts); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkLargeFindMatchesInFile benchmarks per-occurrence match extraction
// from a single large file.
func BenchmarkLargeFindMatchesInFile(b *testing.B) {
	repl := demojify.DefaultReplacements()
	for _, sz := range largeSizes {
		b.Run(sz.name, func(b *testing.B) {
			dir := b.TempDir()
			content := buildLargeMarkdown(sz.bytes)
			path := filepath.Join(dir, "large.md")
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				b.Fatalf("write: %v", err)
			}
			b.SetBytes(int64(len(content)))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := demojify.FindMatchesInFile(path, repl); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkLargeSanitizeFile benchmarks the full sanitize-and-write-back path
// on a single large file. Each iteration re-creates the file so the write
// path is exercised every time.
func BenchmarkLargeSanitizeFile(b *testing.B) {
	opts := demojify.DefaultOptions()
	for _, sz := range largeSizes {
		b.Run(sz.name, func(b *testing.B) {
			dir := b.TempDir()
			content := buildLargeMarkdown(sz.bytes)
			path := filepath.Join(dir, "large.md")
			b.SetBytes(int64(len(content)))
			b.ReportAllocs()
			for b.Loop() {
				// Re-write the dirty file before each sanitize pass.
				if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
					b.Fatalf("write: %v", err)
				}
				if _, err := demojify.SanitizeFile(path, opts); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkLargeReplaceFile benchmarks file-level emoji substitution on a
// large file. Each iteration re-creates the dirty file.
func BenchmarkLargeReplaceFile(b *testing.B) {
	repl := demojify.DefaultReplacements()
	for _, sz := range largeSizes {
		b.Run(sz.name, func(b *testing.B) {
			dir := b.TempDir()
			content := buildLargeMarkdown(sz.bytes)
			path := filepath.Join(dir, "large.md")
			b.SetBytes(int64(len(content)))
			b.ReportAllocs()
			for b.Loop() {
				if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
					b.Fatalf("write: %v", err)
				}
				if _, err := demojify.ReplaceFile(path, repl); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// ---------- v1.3.0: clean-text fast path, []byte input, large trees ----------

// cleanCorpus is emoji-free text of about n bytes. typographic mixes in the
// em dashes, curly quotes and ellipses LLM output is full of, whose UTF-8
// shares its lead byte with many emoji, so the byte scan must decode them.
func cleanCorpus(n int, typographic bool) string {
	line := "The deployment pipeline completed and all integration tests passed. "
	if typographic {
		line = "The pipeline \u2014 as \u201Cplanned\u201D \u2014 completed\u2026 and tests passed. "
	}
	return strings.Repeat(line, n/len(line)+1)[:n]
}

// BenchmarkCleanText measures the path most input takes: text with no emoji
// codepoint is scanned once and returned unchanged, without allocating.
func BenchmarkCleanText(b *testing.B) {
	const size = 1 << 20
	safe := demojify.SafeOptions()
	for _, typo := range []bool{false, true} {
		text := cleanCorpus(size, typo)
		buf := []byte(text)
		kind := "ascii"
		if typo {
			kind = "typographic"
		}
		cases := []struct {
			name string
			fn   func()
		}{
			{"ContainsEmoji", func() { demojify.ContainsEmoji(text) }},
			{"Demojify", func() { demojify.Demojify(text) }},
			{"SanitizeSafe", func() { demojify.SanitizeSafe(text) }},
			{"SanitizeBytes", func() { demojify.SanitizeBytes(buf, safe) }},
			{"ContainsEmojiBytes", func() { demojify.ContainsEmojiBytes(buf, safe) }},
		}
		for _, c := range cases {
			b.Run(kind+"/"+c.name, func(b *testing.B) {
				b.SetBytes(size)
				b.ReportAllocs()
				for b.Loop() {
					c.fn()
				}
			})
		}
	}
}

// BenchmarkSanitizeBytes compares the []byte entry point with converting
// the buffer to a string first, on clean and emoji-bearing input.
func BenchmarkSanitizeBytes(b *testing.B) {
	safe := demojify.SafeOptions()
	inputs := map[string][]byte{
		"clean": []byte(cleanCorpus(100*1024, true)),
		"emoji": []byte(buildLargeMarkdown(100 * 1024)),
	}
	for name, buf := range inputs {
		b.Run(name+"/SanitizeBytes", func(b *testing.B) {
			b.SetBytes(int64(len(buf)))
			b.ReportAllocs()
			for b.Loop() {
				demojify.SanitizeBytes(buf, safe)
			}
		})
		b.Run(name+"/Sanitize(string(b))", func(b *testing.B) {
			b.SetBytes(int64(len(buf)))
			b.ReportAllocs()
			for b.Loop() {
				_ = []byte(demojify.Sanitize(string(buf), safe))
			}
		})
	}
}

// BenchmarkReplaceNonASCII guards the linear per-rune walk: before v1.3.0
// each non-ASCII rune searched the rest of the input, so this took time
// quadratic in its size.
func BenchmarkReplaceNonASCII(b *testing.B) {
	repl := demojify.DefaultReplacements()
	for _, kb := range []int{64, 1024} {
		text := strings.Repeat("\u4E2D\u6587\u5B57", kb*1024/9) + "\u2705"
		b.Run(fmt.Sprintf("%dKB", kb), func(b *testing.B) {
			b.SetBytes(int64(len(text)))
			b.ReportAllocs()
			for b.Loop() {
				demojify.ReplaceCount(text, repl)
			}
		})
	}
}

// writeBenchTree writes files source-like files of about 2 KB each, spread
// over 100 directories; every dirtyEvery-th file ends with an emoji.
func writeBenchTree(b *testing.B, files, dirtyEvery int) string {
	b.Helper()
	dir := b.TempDir()
	body := strings.Repeat("package x // an ordinary line of source text, no emoji\n", 36)
	for i := range files {
		sub := filepath.Join(dir, fmt.Sprintf("d%03d", i%100))
		if err := os.MkdirAll(sub, 0o755); err != nil {
			b.Fatal(err)
		}
		content := body
		if i%dirtyEvery == 0 {
			content += "// done \u2705\n"
		}
		if err := os.WriteFile(filepath.Join(sub, fmt.Sprintf("f%05d.go", i)), []byte(content), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	return dir
}

// BenchmarkScanDirTree scans trees of 1,000 and 10,000 files with 5% and
// 100% of them changed. It reports ns/file and retained-MB, the heap still
// held once the scan returns: ScanDir keeps every finding (each holds its
// file as Original and Cleaned), ScanDirFunc keeps none. The walk is
// sequential, so ns/file is mostly the platform's open-and-read cost.
//
//	go test -run '^$' -bench BenchmarkScanDirTree -benchtime 3x .
func BenchmarkScanDirTree(b *testing.B) {
	for _, files := range []int{1000, 10000} {
		for _, dirty := range []struct {
			name  string
			every int
		}{{"5pct", 20}, {"100pct", 1}} {
			dir := writeBenchTree(b, files, dirty.every)
			cfg := demojify.SafeScanConfig()
			cfg.Root = dir
			// Warm the file cache (and, on Windows, the antivirus scan of
			// newly written files) so neither scanner pays it alone.
			if _, err := demojify.ScanDir(cfg); err != nil {
				b.Fatal(err)
			}
			scanners := []struct {
				name string
				scan func() any
			}{
				{"ScanDir", func() any {
					f, err := demojify.ScanDir(cfg)
					if err != nil {
						b.Fatal(err)
					}
					return f
				}},
				{"ScanDirFunc", func() any {
					n := 0
					if err := demojify.ScanDirFunc(context.Background(), cfg, func(demojify.Finding) error {
						n++
						return nil
					}); err != nil {
						b.Fatal(err)
					}
					return n
				}},
			}
			for _, s := range scanners {
				b.Run(fmt.Sprintf("%dfiles/%s/%s", files, dirty.name, s.name), func(b *testing.B) {
					b.ReportAllocs()
					for b.Loop() {
						s.scan()
					}
					b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*files), "ns/file")
					b.ReportMetric(retainedMB(s.scan), "retained-MB")
				})
			}
		}
	}
}

// retainedMB runs scan once and returns how much more heap is live while
// its result is still reachable than before it ran.
func retainedMB(scan func() any) float64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	result := scan()
	runtime.GC()
	runtime.ReadMemStats(&after)
	runtime.KeepAlive(result)
	return max(0, float64(int64(after.HeapAlloc)-int64(before.HeapAlloc))) / (1 << 20)
}
