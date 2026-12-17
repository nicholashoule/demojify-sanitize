# demojify-sanitize

[![CI](https://github.com/nicholashoule/demojify-sanitize/actions/workflows/ci.yml/badge.svg)](https://github.com/nicholashoule/demojify-sanitize/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/nicholashoule/demojify-sanitize.svg)](https://pkg.go.dev/github.com/nicholashoule/demojify-sanitize)
[![Go Version](https://img.shields.io/github/go-mod/go-version/nicholashoule/demojify-sanitize)](go.mod)
[![License](https://img.shields.io/github/license/nicholashoule/demojify-sanitize)](LICENSE)
[![Zero Dependencies](https://img.shields.io/badge/dependencies-none-brightgreen)](go.mod)

A dependency-free Go library for auditing and detecting emoji clutter, removing or substituting it, and normalizing unnecessary whitespace in text content. It is built for post-processing AI agent output, sanitizing AI or user-submitted content, and functioning as a CI quality gate. `Sanitize` runs removal and normalization as one pipeline, `Replace` substitutes mapped emoji with text equivalents and strips the rest, `ScanDir` audits directory trees, and `ContainsEmoji` provides direct single-string detection.

The [project website](https://nicholashoule.github.io/demojify-sanitize/) gives a one-page tour of installation, usage, the CLI, and the safe defaults.

## Features

- **Emoji removal** -- strips emoji-related codepoints in the documented Unicode ranges; ZWJ, variation-selector, keycap, and tag codepoints are handled
- **Whitespace normalization** -- collapses redundant inline spaces and blank lines while preserving leading indentation
- **Configurable pipeline** -- `Sanitize` runs removal and normalization in one call; `AllowedRanges` and `AllowedEmojis` let callers preserve specific codepoints
- **Safe by construction** -- `SanitizeSafe`, `SafeOptions` and `SafeScanConfig` (v1.2.0) always remove emoji and keep script joiners, so no unset option can turn sanitizing off
- **Script-aware** -- `ScriptAware` (v1.1.0; on in `SafeOptions`) keeps the Zero Width Joiner and standardized variation selectors in Indic, CJK and mathematical text while still removing every emoji; `ContainsEmojiWith` detects under the same options
- **Substitution** -- `Replace` maps 280 built-in emoji to readable text equivalents (e.g., `[PASS]`, `[FAIL]`); custom maps supported
- **Metrics** -- `SanitizeReport` returns emoji count removed and bytes saved alongside the cleaned text
- **Streaming and byte buffers** -- `SanitizeReader` processes an `io.Reader` line by line (lines up to 1 MiB); `SanitizeBytes` and `ContainsEmojiBytes` take `[]byte` and allocate nothing when there is nothing to change
- **JSON-aware** -- `SanitizeJSON` cleans string values only; preserves keys, numbers, booleans, null, and numeric precision
- **Directory scanner** -- `ScanDir` / `ScanDirContext` walk an entire tree and return per-file findings; cancellation supported; `ScanDirFunc` streams them so findings do not accumulate on large trees
- **Safer writes** -- `SanitizeFile`, `ReplaceFile`, `WriteFinding`, and `FixDir` replace a file through a temp file and rename, keep its permissions, and refuse one edited since it was read (`ErrFileChanged`); see [docs/design.md](docs/design.md#writing-files-back)
- **CLI** -- `cmd/demojify` supports audit, strip (`-fix`), substitute (`-sub`), normalize, quiet mode, extension filter, and directory skip
- **Zero external dependencies** -- pure stdlib; no `go.sum` required

## Installation

```bash
go get github.com/nicholashoule/demojify-sanitize@v1.4.0
```

### CLI

```bash
go install github.com/nicholashoule/demojify-sanitize/cmd/demojify@v1.4.0
```

Other ways to install or run it, and every flag: [docs/cli.md](docs/cli.md).

### Quick start

The v1 module keeps the existing import path; no `/v1` suffix is required.

```go
import demojify "github.com/nicholashoule/demojify-sanitize"

// Recommended (v1.2.0): always removes emoji, keeps script joiners,
// leaves whitespace alone. No Options value to leave unset by mistake.
clean := demojify.SanitizeSafe(text)

// Also collapse redundant whitespace:
opts := demojify.SafeOptions()
opts.NormalizeWhitespace = true
clean = demojify.Sanitize(text, opts)
```

How the recommended presets differ from the stable v1 defaults: [Options](#options).

## Integration patterns

### AI responses and content gates

```go
clean := demojify.SanitizeSafe(aiResponse)

// Accepts Indic text with joiners, refuses emoji.
if demojify.ContainsEmojiWith(userInput, demojify.SafeOptions()) {
	return errEmojiNotAllowed
}
```

### Directory scanner and batch fix

```go
cfg := demojify.SafeScanConfig()
findings, err := demojify.ScanDir(cfg)       // every finding, in walk order
fixed, clean, err := demojify.FixDir(".", cfg) // scan and write back
```

For large trees, `ScanDirFunc` hands each finding to a callback instead of
holding them all ([docs/performance.md](docs/performance.md#scanner-memory)).

### Substitution -- replace emoji with meaningful text

```go
repl := demojify.DefaultReplacements()
clean := demojify.Replace("\u2705 tests passed, \u274c build failed", repl)
// "[PASS] tests passed, [FAIL] build failed"
```

### Git pre-commit hook

With [pre-commit](https://pre-commit.com) (from v1.4.0):

```yaml
repos:
  - repo: https://github.com/nicholashoule/demojify-sanitize
    rev: v1.4.0
    hooks:
      - id: demojify
```

It only reports. [Choose the files](docs/git-hooks.md#choosing-the-files) with
`files` and `exclude`, and see [Rewriting](docs/git-hooks.md#rewriting) before
adding `-sub` or `-fix`. A rewrite follows the project's
[`.editorconfig`](docs/cli.md#editorconfig) and changes only the spaces
[beside an emoji](docs/spacing.md).

[docs/git-hooks.md](docs/git-hooks.md) has its options, and plain Git hooks for
macOS, Linux and Windows: audit, auto-fix, substitution, and the Go API variant.

### Streams, byte buffers and JSON

```go
opts := demojify.SafeOptions()
err := demojify.SanitizeReader(llmStream, &out, opts) // line by line
buf = demojify.SanitizeBytes(buf, opts)                // buf itself, no allocation, when clean
js, err := demojify.SanitizeJSON(jsonBytes, opts)     // string values only
```

Never run `Sanitize` over raw JSON bytes: it would edit keys and string
contents without knowing the structure. `SanitizeJSON` cleans string values
only ([details](docs/design.md#json-sanitization)).

See [example_test.go](example_test.go) for additional runnable patterns
(HTTP handler, pre-commit/CI, file write-back, per-occurrence matching).

## API

Full signatures and doc comments are on
[pkg.go.dev](https://pkg.go.dev/github.com/nicholashoule/demojify-sanitize).

### Core functions

| Function | Purpose |
|----------|---------|
| `SanitizeSafe(text) string` | Recommended: `Sanitize` with `SafeOptions()` (v1.2.0) |
| `Sanitize(text, opts) string` | Configurable pipeline: emoji removal then whitespace normalization |
| `SanitizeBytes(b, opts) []byte` | `Sanitize` for a byte slice; returns `b` itself, without allocating, when nothing changes (v1.3.0) |
| `SanitizeFile(path, opts) (bool, error)` | Sanitize a file in place; no write when clean |
| `Demojify(text) string` | Strip recognized emoji-related codepoints |
| `ContainsEmoji(text) bool` | Detect emoji presence |
| `ContainsEmojiWith(text, opts) bool` | Detect what `Sanitize` with opts would remove (honors `ScriptAware`, `AllowedRanges`, `AllowedEmojis`); a zero `Options` answers as `ContainsEmoji` |
| `ContainsEmojiBytes(b, opts) bool` | `ContainsEmojiWith` for a byte slice, without converting it (v1.3.0) |
| `CountEmoji(text) int` | Count emoji codepoint occurrences |
| `BytesSaved(text) int` | Bytes freed by emoji removal |
| `Normalize(text) string` | Collapse redundant whitespace (preserves leading indentation) |
| `TechnicalSymbolRanges() []*unicode.RangeTable` | Pre-built ranges for check marks, gears, etc. -- pass to `AllowedRanges` |
| `UnicodeVersion` | Unicode version the emoji ranges were checked against: `"17.0"` (v1.3.0) |

### Reporting and streaming

| Function / Type | Purpose |
|-----------------|--------|
| `SanitizeReport(text, opts) SanitizeResult` | Sanitize with structured metrics (emoji count, bytes saved) |
| `SanitizeResult` | Cleaned text plus `EmojiRemoved` and `BytesSaved` fields |
| `SanitizeReader(r, w, opts) error` | Line-by-line streaming sanitization (LLM streams, MCP payloads) |
| `SanitizeJSON(data, opts) ([]byte, error)` | Sanitize JSON string values only; preserves structure and numeric precision |

### Substitution

| Function | Purpose |
|----------|---------|
| `Replace(text, repl) string` | Map emoji to text equivalents; strip unmapped remainder |
| `ReplaceFile(path, repl) (int, error)` | `Replace` a file in place; no write when clean |
| `ReplaceCount(text, repl) (string, int)` | Replace and return substitution count |
| `FindAll(text) []string` | Distinct emoji sequences in text |
| `FindAllMapped(text, repl) []string` | Mapped keys found in text |
| `DefaultReplacements() map[string]string` | Built-in 280-entry emoji-to-text map ([full list](docs/replacements.md)) |

### Scanner

| Function / Type | Purpose |
|-----------------|---------|
| `ScanDir(cfg) ([]Finding, error)` | Walk directory tree, return findings |
| `ScanDirContext(ctx, cfg) ([]Finding, error)` | Context-aware scan with cancellation support |
| `ScanDirFunc(ctx, cfg, fn) error` | Streaming scan: `fn` gets each finding as its file is scanned; none are retained (v1.3.0) |
| `ScanFile(path, opts) (*Finding, error)` | Check a single file |
| `FindMatchesInFile(path, repl) ([]Match, error)` | Per-occurrence match detail (line, column, context) |
| `WriteFinding(path, f) (bool, error)` | Write a finding's cleaned content back |
| `FixDir(root, cfg) (fixed, clean int, err error)` | Scan and fix an entire directory tree in one call |
| `SafeScanConfig()` | Recommended: `DefaultScanConfig()` with `SafeOptions()` (v1.2.0) |
| `ScanConfig` / `DefaultScanConfig()` | Scanner configuration (root, skip dirs, extensions, `MaxFileBytes` = `DefaultMaxFileBytes`, etc.) |
| `Finding` | Path, HasEmoji, Original, Cleaned, Matches |
| `Match` | Sequence, Replacement, Line, Column, Context |

### Errors

| Error | Returned by |
|-------|-------------|
| `ErrFileChanged` | `SanitizeFile`, `ReplaceFile`, `WriteFinding`, `FixDir` (wrapped): the file was edited since it was read, so nothing was written. Best-effort ([docs/design.md](docs/design.md#writing-files-back)) |
| `ErrMultipleJSONValues` | `SanitizeJSON`: the input holds more than one JSON value |

### Options

```go
type Options struct {
	RemoveEmojis        bool               // strip emoji / pictographic characters
	NormalizeWhitespace bool               // collapse redundant spaces and blank lines
	AllowedRanges       []*unicode.RangeTable // preserve emoji in these Unicode ranges
	AllowedEmojis       []string           // preserve specific emoji strings (exact match)
	ScriptAware         bool               // keep ZWJ and FE00-FE0D outside emoji sequences (v1.1.0)
}

func SafeOptions() Options    // recommended: RemoveEmojis + ScriptAware (v1.2.0)
func DefaultOptions() Options // RemoveEmojis + NormalizeWhitespace (not script-aware)
```

The zero `Options` disables every step, so `Sanitize(text, Options{})` returns
`text` unchanged: stable v1 behavior that a forgotten field turns into a silent
pass-through. Start from `SafeOptions()` instead.

`ScriptAware` is off in a zero `Options` and in `DefaultOptions` (v1
behavior), so the Zero Width Joiner that Devanagari, Malayalam and Sinhala use
is removed wherever it appears; `SafeOptions` turns it on
([rules](docs/unicode-coverage.md#script-aware-removal-optionsscriptaware-v110)).

`AllowedRanges` and `AllowedEmojis` can be combined. Empty strings in
`AllowedEmojis` and empty keys in replacement maps are silently skipped.

```go
// Remove recognized emoji except rocket and thumbs-up.
opts := demojify.SafeOptions()
opts.AllowedEmojis = []string{"\U0001F680", "\U0001F44D"}
clean := demojify.Sanitize(text, opts)
```

## Unicode emoji coverage

Every emoji with default emoji presentation in Unicode 17.0 (`UnicodeVersion`)
is removed; copyright, registered and trademark signs, technical arrows and
all writing systems are kept. The ranges, the complete kept set, and how
Unicode updates are handled: [docs/unicode-coverage.md](docs/unicode-coverage.md).

## Design and documentation

| Document | Contents |
|----------|----------|
| [docs/design.md](docs/design.md) | Architecture rationale: zero-dependency policy, pipeline order, error handling, temp-file write strategy |
| [docs/replacements.md](docs/replacements.md) | Full `DefaultReplacements()` reference: all 280 entries organized by category |
| [docs/unicode-coverage.md](docs/unicode-coverage.md) | `emojiRE` ranges, intentional exclusions (copyright, trademark, math arrows), substitution vs. stripping, Unicode updates |
| [docs/performance.md](docs/performance.md) | Throughput, allocations, concurrency, and scanner memory on large trees, with benchmarks |
| [docs/cli.md](docs/cli.md) | `cmd/demojify` CLI reference: flags, exit codes, output format, examples |
| [docs/spacing.md](docs/spacing.md) | What happens to the spaces around an emoji: the rules, and every case with its result |
| [docs/ci.md](docs/ci.md) | CI pipeline integration: GitHub Actions, GitLab CI, test-based gates, JSON tooling |
| [docs/git-hooks.md](docs/git-hooks.md) | Pre-commit hook integration: shell and Go examples, auto-fix, substitution |

## License

See [LICENSE](LICENSE).
