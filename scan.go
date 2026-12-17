// Directory and single-file scanning: ScanConfig, Finding, Match, and the
// WalkDir pipeline (scanDirEach) shared by ScanDir, ScanDirContext,
// ScanDirFunc, and FixDir; ScanFile checks one file.
//
// Invariants other files rely on:
//   - The walk runs on the calling goroutine and hands each Finding to an
//     emit callback; only ScanDir, ScanDirContext and FixDir collect them.
//   - Replacement keys are sorted longest-first once per walk and passed to
//     applyReplacer and buildMatches; never re-sort per file.
//   - When NormalizeWhitespace is off, cleanup touches only changed lines
//     (tidyChangedLines) and CRLF is restored only for pure-CRLF files.
//   - SkipExtensions and MaxFileBytes are checked before the file is opened;
//     binary detection is a NUL sniff of the first 512 bytes (isBinary), and
//     readText bounds the whole read, sniff included, by MaxFileBytes.
//   - Only the root may be a link to a directory or something other than a
//     file: holdsNoFile skips such entries below it, before they are opened.
//   - Under Options.ScriptAware the Replacements path keeps script joiners
//     too: applyReplacer and buildMatches both consult keepInScript.
//   - Finding.Path is slash-separated and relative to Root for ScanDir but
//     is the path argument as given for ScanFile.
//
// Rationale: docs/design.md, "File scanner and error handling".

package demojify

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// ScanConfig configures how [ScanDir] walks and checks files in a directory
// tree. Use [DefaultScanConfig] for sensible defaults.
type ScanConfig struct {
	// Root is the directory to scan. An empty string is treated as ".".
	Root string

	// SkipDirs lists directory names (or trailing-slash variants) to skip
	// during scanning. A directory is skipped whenever its name matches an
	// entry exactly, regardless of how deep it is in the tree -- so "vendor/"
	// skips both a top-level vendor/ directory and any nested subdir/vendor/.
	// Use forward slashes regardless of operating system (e.g., ".git/",
	// "vendor/", "node_modules/").
	SkipDirs []string

	// ExemptFiles lists base filenames that are exempt from checks.
	// A file whose base name matches any entry in this slice is skipped
	// entirely (e.g., "README.md").
	ExemptFiles []string

	// ExemptSuffixes lists file name suffixes that are exempt from checks.
	// For example, "_test.go" exempts all Go test files. This is the
	// project-policy denylist callers are expected to tune (e.g. clear it
	// to scan test files); it is independent of SkipExtensions.
	ExemptSuffixes []string

	// SkipExtensions lists file name suffixes for binary, minified, and
	// compressed files that must never be scanned or rewritten. Matching
	// uses the same suffix rule as ExemptSuffixes but is kept as a separate
	// field so that clearing ExemptSuffixes (the documented way to scan
	// *_test.go files) does not also re-enable scanning of minified assets
	// or compressed archives. A file is skipped before it is opened, so
	// entries here also save I/O. This complements -- and runs before --
	// the NUL-byte binary sniff, which only inspects the first 512 bytes
	// and therefore misses minified text (.min.js/.min.css) and compressed
	// files whose first NUL byte falls past that window.
	// [DefaultScanConfig] populates this with a comprehensive default set.
	SkipExtensions []string

	// Extensions filters which file types to scan. Only files whose names
	// end with one of these extensions are checked. An empty or nil slice
	// (the default) means all files are checked regardless of extension.
	// Set this to a specific list (e.g., []string{".go", ".md"}) to
	// restrict scanning to those file types only.
	Extensions []string

	// MaxFileBytes is the maximum file size in bytes that ScanDir will read.
	// Files larger than this value are silently skipped; the read itself is
	// bounded too (at most MaxFileBytes+1 bytes, binary sniff included), so
	// a file that grows past the limit after its size is checked is skipped
	// rather than read whole. A value of zero (or a negative value) disables
	// the limit and all files are read regardless of size; that is the
	// stable v1 behavior, so prefer [DefaultScanConfig] or [SafeScanConfig],
	// which set it to [DefaultMaxFileBytes] (1 MiB).
	MaxFileBytes int64

	// Options configures the sanitization pipeline applied to each file's
	// content. See [Options] and [DefaultOptions].
	Options Options

	// Replacements maps emoji (or other Unicode) sequences to text substitutes.
	// When non-empty, [ScanDir] cleans files with [Replace] instead of [Sanitize],
	// so matched sequences are substituted before any residual emoji are stripped.
	// Longer keys are matched before shorter ones (variation-selector aware).
	// Has no effect on [ScanFile], which accepts only [Options].
	//
	// NOTE: When Replacements is non-empty, [Options.RemoveEmojis],
	// [Options.AllowedRanges], and [Options.AllowedEmojis] are ignored
	// because residual unmapped emoji are always stripped, as by [Replace].
	// [Options.ScriptAware] is honored: an unmapped Zero Width Joiner or
	// variation selector that shapes script text is kept, exactly as
	// [Sanitize] keeps it ([Replace] itself takes no Options and is not
	// script-aware). [Options.NormalizeWhitespace] is honored after
	// substitution; when enabled it runs unconditionally on every scanned
	// file. Replacement values are emitted verbatim, so to preserve specific
	// codepoints during replacement-based scans, add them to the
	// Replacements map with identity values (key == value).
	Replacements map[string]string

	// CollectMatches controls whether [ScanDir] populates [Finding.Matches] for
	// each file whose content differs from its sanitized form. When true, every
	// matched codepoint sequence -- replacement keys (which may include
	// non-emoji characters) and unmapped emoji -- is recorded with its line,
	// column, and surrounding context. Setting this flag carries a small
	// per-file allocation cost; leave it false for bulk audits that only need
	// the cleaned text.
	CollectMatches bool
}

// DefaultMaxFileBytes is the per-file read limit [DefaultScanConfig] and
// [SafeScanConfig] set in [ScanConfig.MaxFileBytes]: 1 MiB. Added in v1.2.0.
const DefaultMaxFileBytes int64 = 1 << 20

// SafeScanConfig returns [DefaultScanConfig] with [SafeOptions] in place of
// its Options: the same filters and the [DefaultMaxFileBytes] limit, with
// script-aware emoji removal (a Zero Width Joiner or variation selector in
// Indic, CJK or mathematical text is not a finding). It is the recommended
// starting point for new scans. Added in v1.2.0.
func SafeScanConfig() ScanConfig {
	cfg := DefaultScanConfig()
	cfg.Options = SafeOptions()
	return cfg
}

// DefaultScanConfig returns a ScanConfig suitable for auditing a typical Go
// module repository or AI-agent workspace. It skips .git/, vendor/, and
// node_modules/ directories, exempts *_test.go files, and scans all file
// types by default (Extensions is nil). Files larger than 1 MiB are skipped
// to avoid reading large files into memory, and binary files (detected by a
// NUL byte in the first 512 bytes) are always skipped regardless of size.
//
// SkipExtensions is pre-populated with a comprehensive set of binary,
// minified, compressed, and media suffixes (e.g. .min.js, .css.map, .gz,
// .bz2, .zip, .png, .woff2, .pdf, .wasm). These are never scanned or
// rewritten, which both prevents false positives in minified assets and
// avoids the I/O of opening files the emoji audit can never meaningfully
// act on. Because SkipExtensions is independent of ExemptSuffixes, this
// protection survives clearing ExemptSuffixes to scan test files.
//
// NOTE for downstream consumers: the default config exempts *_test.go files
// via ExemptSuffixes. This is appropriate for scanning this module's own repo
// (where test files intentionally contain literal emoji as input data), but
// downstream projects that want to scan their own test files should clear or
// override ExemptSuffixes (binary/minified protection in SkipExtensions is
// retained):
//
//	cfg := demojify.DefaultScanConfig()
//	cfg.ExemptSuffixes = nil // scan test files too
//
// To restrict scanning to specific extensions, set Extensions explicitly:
//
//	cfg := demojify.DefaultScanConfig()
//	cfg.Extensions = []string{".go", ".md"}
//
// Whitespace normalization is disabled because file formatters (gofmt,
// editors) own trailing-newline conventions.
func DefaultScanConfig() ScanConfig {
	return ScanConfig{
		Root:           ".",
		SkipDirs:       []string{".git/", "vendor/", "node_modules/"},
		ExemptSuffixes: []string{"_test.go"},
		SkipExtensions: defaultSkipExtensions(),
		Extensions:     nil, // scan all file types
		MaxFileBytes:   DefaultMaxFileBytes,
		Options: Options{
			RemoveEmojis: true,
		},
	}
}

// defaultSkipExtensions returns the binary/minified/compressed/media file
// suffixes that [DefaultScanConfig] never scans. A fresh slice is returned on
// every call so callers can mutate the result without affecting other configs,
// matching the behavior of the other DefaultScanConfig slice fields.
func defaultSkipExtensions() []string {
	return []string{
		// Minified web assets: text, but a single line -- emoji removal or
		// whitespace normalization would corrupt them and findings are noise.
		".min.js", ".min.css",
		// Source maps: large generated JSON, never authored by hand.
		".js.map", ".css.map",
		// Compressed and archive formats.
		".gz", ".tgz", ".bz", ".bz2", ".xz", ".zst",
		".zip", ".tar", ".7z", ".br",
		// Images.
		".png", ".jpg", ".jpeg", ".gif", ".webp", ".ico", ".bmp", ".svgz",
		// Fonts.
		".woff", ".woff2", ".ttf", ".otf", ".eot",
		// Media.
		".mp3", ".mp4", ".wav", ".mov", ".webm", ".ogg",
		// Documents and compiled binaries.
		".pdf", ".exe", ".dll", ".so", ".dylib", ".wasm", ".class", ".jar",
	}
}

// Match describes a single matched codepoint sequence within a scanned file.
// A match may be an emoji detected by the internal regex, or any mapped
// sequence from [ScanConfig.Replacements] (which may include non-emoji
// codepoints such as arrows or geometric shapes). When Replacements is
// empty, only emoji codepoints are recorded.
// It is populated in [Finding.Matches] when [ScanConfig.CollectMatches] is true.
type Match struct {
	// Sequence is the matched codepoint sequence. This may hold non-emoji
	// sequences (such as arrows or geometric shapes) when
	// [ScanConfig.Replacements] maps those codepoints.
	Sequence string

	// Replacement is the value from [ScanConfig.Replacements] for this
	// sequence, or an empty string if the sequence is not mapped.
	Replacement string

	// Line is the 1-based line number where the match was found.
	Line int

	// Column is the 0-based byte offset within the line.
	Column int

	// Context is the full line text containing the match.
	Context string
}

// Finding describes a file whose content differs from its sanitized form.
// Callers can inspect [Finding.HasEmoji] to determine if emoji was detected
// and write [Finding.Cleaned] back to the file to remediate it.
type Finding struct {
	// Path is the forward-slash normalized file path.
	//
	// When produced by [ScanDir], Path is relative to cfg.Root.
	// When produced by [ScanFile], Path is the argument as passed by the caller
	// (absolute or relative to the process working directory), forward-slash
	// normalized. The two sources are therefore not directly comparable unless
	// the caller passes a root-relative path to [ScanFile].
	Path string

	// HasEmoji reports whether [ContainsEmoji] detected emoji in the file
	// (with [Options.ScriptAware], whether [ContainsEmojiWith] did).
	HasEmoji bool

	// Original is the file's content before sanitization.
	Original string

	// Cleaned is the file content after applying the configured sanitization
	// or replacement pipeline.
	Cleaned string

	// Matches holds per-occurrence detail for every matched codepoint sequence
	// found in Original. When [ScanConfig.Replacements] is non-empty, this includes
	// both replacement keys (which may be non-emoji) and unmapped emoji.
	// It is only populated when [ScanConfig.CollectMatches] is true;
	// otherwise it is nil.
	Matches []Match
}

// ScanDir walks the directory tree rooted at cfg.Root and returns a [Finding]
// for every file whose content would change after cleaning. When
// [ScanConfig.Replacements] is non-empty, each file is cleaned as by [Replace]
// (mapped-sequence substitution plus stripping of residual unmapped emoji,
// script-aware under [Options.ScriptAware]); otherwise emoji removal is
// applied per cfg.Options.
//
// When [Options.NormalizeWhitespace] is enabled, whitespace normalization
// is applied unconditionally to every scanned file, regardless of whether
// emoji were found or replaced. This guarantees that redundant whitespace
// is always cleaned in a single pass.
//
// When [Options.NormalizeWhitespace] is disabled, a lighter cleanup still
// runs on files that changed: inline whitespace runs are collapsed and
// trailing whitespace trimmed, but only on the lines that emoji removal or
// substitution actually touched. Untouched lines keep their exact
// whitespace, so column alignment elsewhere in the file is preserved.
//
// Files matching ExemptFiles, ExemptSuffixes, SkipExtensions, or outside the
// Extensions filter are skipped. Directories matching SkipDirs are not entered.
// Files larger than cfg.MaxFileBytes are silently skipped (zero disables the
// limit). Binary files (detected by a NUL byte in the first 512 bytes) are
// silently skipped.
//
// A symbolic link to a file is scanned as that file, under the link's path. A
// link to a directory is not followed, unless it is cfg.Root itself; it is
// skipped, as are links that are broken or lead back to themselves, named
// pipes, sockets and devices.
//
// Unlike the pure-string functions in this package, ScanDir performs file I/O
// and therefore returns an error when the filesystem is inaccessible.
func ScanDir(cfg ScanConfig) ([]Finding, error) { //nolint:gocritic // hugeParam: ScanConfig is passed by value per public API contract
	findings, _, err := scanDirCounted(context.Background(), cfg)
	return findings, err
}

// ScanDirContext is like [ScanDir] but accepts a [context.Context] for
// cancellation support. When the context is canceled the directory walk
// stops and ScanDirContext returns the context error along with any
// findings collected before cancellation. Agent orchestrators and MCP
// servers can use this to enforce timeouts on large repository scans.
func ScanDirContext(ctx context.Context, cfg ScanConfig) ([]Finding, error) { //nolint:gocritic // hugeParam: ScanConfig is passed by value per public API contract
	findings, _, err := scanDirCounted(ctx, cfg)
	return findings, err
}

// ScanDirFunc walks cfg.Root as [ScanDirContext] does but, instead of
// collecting findings, calls fn with each one as soon as its file has been
// scanned, in the order [ScanDir] would return them. No finding is kept
// after fn returns, so findings do not accumulate: one is live at a time,
// holding its file twice (as Original and Cleaned) and, with
// [ScanConfig.CollectMatches], its Matches, plus whatever fn keeps. The walk
// itself holds what [filepath.WalkDir] holds, the entries of each directory
// on the current path, so a very wide directory still costs memory.
//
// A non-nil error from fn stops the walk and is returned. As with
// [filepath.WalkDir], [filepath.SkipAll] stops the walk and ScanDirFunc
// returns nil, and [filepath.SkipDir] skips the rest of the finding's
// directory. When ctx
// is canceled the walk stops and the context error is returned. fn is
// called from the calling goroutine, one finding at a time. Added in v1.3.0.
func ScanDirFunc(ctx context.Context, cfg ScanConfig, fn func(Finding) error) error { //nolint:gocritic // hugeParam: ScanConfig is passed by value per public API contract
	_, err := scanDirEach(ctx, cfg, fn)
	return err
}

// scanDirCounted is the internal implementation of [ScanDir]. It returns
// the same findings slice plus a count of every qualifying text file that
// was scanned (whether or not its content changed). Callers that need the
// total file count -- such as [FixDir] -- use this directly.
func scanDirCounted(ctx context.Context, cfg ScanConfig) ([]Finding, int, error) { //nolint:gocritic // hugeParam: mirrors public API callers
	var findings []Finding
	scanned, err := scanDirEach(ctx, cfg, func(f Finding) error {
		findings = append(findings, f)
		return nil
	})
	return findings, scanned, err
}

// scanDirEach is the walk behind [ScanDir], [ScanDirFunc] and [FixDir]: it
// passes each finding to emit in walk order and returns the number of
// qualifying text files scanned. An error from emit ends the walk as a walk
// error does.
func scanDirEach(ctx context.Context, cfg ScanConfig, emit func(Finding) error) (int, error) { //nolint:gocritic // hugeParam: mirrors public API callers
	root := cfg.Root
	if root == "" {
		root = "."
	}
	// WalkDir does not enter a root that is a link to a directory, unless a
	// trailing separator makes the system resolve it.
	if info, err := os.Lstat(root); err == nil && !info.IsDir() {
		if target, err := os.Stat(root); err == nil && target.IsDir() {
			root += string(filepath.Separator)
		}
	}

	// Precompute trimmed skip-dir names so strings.TrimSuffix is not
	// called on every directory entry during the walk.
	trimmedSkips := make([]string, len(cfg.SkipDirs))
	for i, s := range cfg.SkipDirs {
		trimmedSkips[i] = strings.TrimSuffix(s, "/")
	}

	// Pre-sort replacement keys once so the walk callback does not re-sort
	// for every file.
	var replKeys []string
	if len(cfg.Replacements) > 0 {
		replKeys = sortedKeys(cfg.Replacements)
	}

	var scanned int

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		// Check for context cancellation.
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		if err != nil {
			return err
		}

		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			rel = path
		}
		norm := filepath.ToSlash(rel)

		// Skip excluded directories by base name. The root (norm == ".")
		// is never skipped so that scanning always begins.
		if d.IsDir() {
			if norm != "." {
				name := d.Name()
				if slices.Contains(trimmedSkips, name) {
					return filepath.SkipDir
				}
			}
			return nil
		}

		// Extensions filter.
		if len(cfg.Extensions) > 0 {
			matched := false
			for _, ext := range cfg.Extensions {
				if strings.HasSuffix(d.Name(), ext) {
					matched = true
					break
				}
			}
			if !matched {
				return nil
			}
		}

		// Exempt files by base name.
		base := d.Name()
		if slices.Contains(cfg.ExemptFiles, base) {
			return nil
		}

		// Exempt files by suffix.
		for _, suffix := range cfg.ExemptSuffixes {
			if strings.HasSuffix(base, suffix) {
				return nil
			}
		}

		// Skip binary, minified, and compressed files by extension. This
		// runs before the size guard and the file open so these files cost
		// no I/O, and it catches minified text (.min.js/.min.css) and
		// compressed files whose first NUL byte falls past the sniff window
		// that the binary check below would otherwise miss.
		for _, ext := range cfg.SkipExtensions {
			if strings.HasSuffix(base, ext) {
				return nil
			}
		}

		// Skip what holds no file to read. The root is never skipped: a
		// caller who names a pipe or a broken link gets its content or an
		// error, not an empty result.
		if norm != "." && holdsNoFile(path, d) {
			return nil
		}

		// MaxFileBytes size guard -- skip large files.
		if cfg.MaxFileBytes > 0 {
			info, infoErr := d.Info()
			if infoErr != nil {
				return infoErr
			}
			if info.Size() > cfg.MaxFileBytes {
				return nil
			}
		}

		// Sniff for a binary file before committing to a full read, and
		// bound the whole read, sniff included, by MaxFileBytes: a file
		// that grew past the limit since the size check (or a symlink,
		// whose checked size is the link's own) is skipped, never read
		// whole.
		f, openErr := os.Open(path)
		if openErr != nil {
			return openErr
		}
		data, skip, readErr := readText(f, cfg.MaxFileBytes)
		_ = f.Close()
		if readErr != nil {
			return readErr
		}
		if skip {
			return nil
		}
		original := string(data)

		// Count this file as scanned -- it passed all filters and is a
		// qualifying text file.
		scanned++

		// Clean the file content. Emoji removal (or replacement-based
		// substitution) runs first. Whitespace normalization, when enabled,
		// runs unconditionally on the result.
		var cleaned string
		switch {
		case len(replKeys) > 0:
			cleaned = applyReplacer(original, cfg.Replacements, replKeys, cfg.Options.ScriptAware)
		case cfg.Options.RemoveEmojis:
			cleaned = removeEmoji(original, cfg.Options)
		default:
			cleaned = original
		}

		if cfg.Options.NormalizeWhitespace {
			cleaned = Normalize(cleaned)
		} else if cleaned != original {
			// When full normalization is not requested, still collapse runs
			// of inline spaces and tabs left behind as artifacts of emoji
			// removal or substitution (e.g. two spaces where an emoji used to
			// sit), and trim trailing whitespace those artifacts create.
			// This cleanup is scoped to the lines that emoji removal actually
			// changed: untouched lines keep their exact whitespace, so
			// column-aligned comments and gofmt tab alignment elsewhere in
			// the file survive a fix pass (see tidyChangedLines).
			// Normalize CRLF/CR to LF so line-based comparison is consistent
			// across platforms, then restore the original line-ending
			// convention. This prevents emoji removal from silently changing
			// \r\n → \n for every CRLF file touched, which would create noisy
			// git diffs unrelated to the emoji changes.
			// Only treat the file as pure-CRLF (and restore \r\n) when every
			// line break is \r\n -- no bare \n and no bare \r; mixed files
			// are left with LF so we do not spread \r\n further than the
			// file's own convention.
			withoutCRLF := strings.ReplaceAll(original, "\r\n", "")
			hasCRLF := strings.Contains(original, "\r\n") &&
				!strings.ContainsAny(withoutCRLF, "\r\n")
			cleaned = tidyChangedLines(crlfReplacer.Replace(original), crlfReplacer.Replace(cleaned))
			// Restore Windows line endings when the original used them and the
			// caller did not request full whitespace normalization. At this
			// point all line endings in cleaned are bare \n (crlfReplacer ran
			// above), so the replacement is safe and will not produce \r\r\n.
			if hasCRLF {
				cleaned = strings.ReplaceAll(cleaned, "\n", "\r\n")
			}
		}

		if cleaned != original {
			f := Finding{
				Path:     norm,
				HasEmoji: findingHasEmoji(original, cfg.Options),
				Original: original,
				Cleaned:  cleaned,
			}
			if cfg.CollectMatches {
				f.Matches = buildMatches(original, cfg.Replacements, replKeys, cfg.Options.ScriptAware)
			}
			return emit(f)
		}

		return nil
	})

	return scanned, err
}

// holdsNoFile reports whether the walk entry d at path is, or links to,
// something other than a file: a directory (which the walk does not enter
// through a link), a named pipe (opening one blocks until something writes to
// it), a socket or a device. A link whose target does not exist, or that leads
// back to itself, counts too. Any other failure to resolve a link is left for
// the open to report.
func holdsNoFile(path string, d os.DirEntry) bool {
	if d.Type().IsRegular() {
		return false
	}
	info, err := os.Stat(path)
	if err != nil {
		return errors.Is(err, fs.ErrNotExist) || isLinkLoop(err)
	}
	// Not !IsRegular: Windows marks some readable files, such as cloud
	// placeholders, as irregular.
	const noFile = fs.ModeDir | fs.ModeNamedPipe | fs.ModeSocket | fs.ModeDevice | fs.ModeCharDevice
	return info.Mode()&noFile != 0
}

// buildMatches scans text line by line and returns a Match for every matched
// codepoint sequence. When replacements is non-empty, replacement keys are
// matched first using the same longest-key-first greedy walk as [Replace]
// and [FindAllMapped]; remaining unmapped emoji are then matched by [emojiLen].
// Replacement keys may include non-emoji sequences (such as arrows or
// geometric shapes); those are recorded alongside emoji matches.
//
// Each Match records the matched sequence, its 1-based line and 0-based
// byte-column within that line, the full line as context, and the mapped
// replacement string (empty if not in replacements).
//
// With scriptAware, a joiner or variation selector that [keepInScript] calls
// script text is not a match, since the cleaning step keeps it.
//
// The keys parameter must be the replacement map keys sorted by descending
// byte length (longest first). Callers that have already sorted keys (e.g.,
// [ScanDir]) pass them directly to avoid re-sorting per file.
func buildMatches(text string, replacements map[string]string, keys []string, scriptAware bool) []Match {
	var byFirst [256][]string
	for _, k := range keys {
		byFirst[k[0]] = append(byFirst[k[0]], k)
	}

	var matches []Match
	lines := strings.Split(text, "\n")
	for lineIdx, line := range lines {
		context := line
		if lineIdx < len(lines)-1 {
			context = strings.TrimSuffix(context, "\r")
		}
		for i := 0; i < len(line); {
			// Try each replacement key longest-first so variation-selector
			// sequences (e.g., U+26A0 U+FE0F) are attributed to the combined key.
			matched := false
			for _, k := range byFirst[line[i]] {
				if strings.HasPrefix(line[i:], k) {
					matches = append(matches, Match{
						Sequence: k,

						Replacement: replacements[k],
						Line:        lineIdx + 1,
						Column:      i,
						Context:     context,
					})
					i += len(k)
					matched = true
					break
				}
			}
			if matched {
				continue
			}
			// No replacement key matched; fall back to the emoji class for
			// unmapped emoji, checking this rune only (see emojiLen).
			if n := emojiLen(line[i:]); n > 0 {
				seq := line[i : i+n]
				// A line break is never an emoji base, so judging a joiner
				// within its line is the same as judging it in the text.
				if scriptAware {
					if r, _ := utf8.DecodeRuneInString(seq); keepInScript(line, i, i+n, r) {
						i += n
						continue
					}
				}
				matches = append(matches, Match{
					Sequence: seq,

					Replacement: "",
					Line:        lineIdx + 1,
					Column:      i,
					Context:     context,
				})
				i += n
			} else {
				_, size := utf8.DecodeRuneInString(line[i:])
				i += size
			}
		}
	}
	return matches
}

// ScanFile checks a single file against opts and returns a [Finding] if the
// file's content would change after sanitization, or nil if the file is
// already clean. Binary files (detected by a NUL byte in the first 512 bytes)
// are silently skipped and return (nil, nil), matching the behavior of
// [ScanDir]. [Finding.Path] is set to path with forward slashes; it is not
// made relative to any root. Pass a root-relative path to obtain a [Finding]
// whose Path is comparable to those returned by [ScanDir].
//
// Unlike the pure-string functions in this package, ScanFile performs file I/O
// and therefore returns an error when the file is inaccessible.
func ScanFile(path string, opts Options) (*Finding, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if isBinary(data) {
		return nil, nil
	}
	original := string(data)
	cleaned := Sanitize(original, opts)
	if cleaned == original {
		return nil, nil
	}
	return &Finding{
		Path:     filepath.ToSlash(path),
		HasEmoji: findingHasEmoji(original, opts),
		Original: original,
		Cleaned:  cleaned,
	}, nil
}

// FindMatchesInFile reads the file at path and returns a [Match] for every
// matched sequence found, with [Match.Replacement] populated from the
// replacements map (empty string if the sequence is not mapped). Matches
// are ordered by line then column.
//
// Matching uses two passes per line: replacement keys are tried first
// (longest-first, so variation-selector sequences are consumed atomically),
// then any remaining codepoints are checked against the internal emoji regex.
// Because replacement keys may include non-emoji sequences (e.g., arrows),
// the returned matches are not limited to emoji codepoints. Returns nil and
// no error when the file contains no matched sequences.
//
// Binary files (detected by a NUL byte in the first 512 bytes) are silently
// skipped and return (nil, nil), matching the behavior of [ScanDir] and
// [ScanFile].
//
// Unlike [ScanDir] with CollectMatches, this function does not filter or
// sanitize the file; it only collects match metadata.
//
// FindMatchesInFile returns an error for any filesystem failure.
func FindMatchesInFile(path string, replacements map[string]string) ([]Match, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if isBinary(data) {
		return nil, nil
	}
	return buildMatches(string(data), replacements, sortedKeys(replacements), false), nil
}
