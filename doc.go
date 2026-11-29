// Package demojify detects, removes, or substitutes emoji-related codepoints
// and normalizes redundant whitespace. It is suitable for AI output, submitted
// content, text files, and CI quality gates. The package has no third-party
// dependencies.
//
// # Text processing
//
// [Sanitize] combines configurable emoji removal and whitespace normalization.
// [Demojify], [ContainsEmoji], [CountEmoji], [BytesSaved], and [Normalize]
// expose the individual operations. For the common case, the recommended
// entry point (v1.2.0) always removes emoji and keeps script joiners:
//
//	clean := demojify.SanitizeSafe(text)
//
// [SafeOptions] is the same configuration as an [Options] value, and
// [SafeScanConfig] the scanner preset built on it. The v1 defaults are
// stable and unchanged: a zero [Options] passes text through, and
// [DefaultOptions], [DefaultScanConfig] and [ContainsEmoji] are not
// script-aware.
//
// [SanitizeReport] returns a [SanitizeResult] with removal metrics,
// [SanitizeReader] streams an [io.Reader] line by line, and [SanitizeJSON]
// cleans only the string values of a JSON document, returning
// [ErrMultipleJSONValues] for concatenated documents. [Options.AllowedRanges]
// and [Options.AllowedEmojis] preserve specific codepoints, and
// [TechnicalSymbolRanges] supplies a ready-made allow list.
// [Options.ScriptAware] keeps the Zero Width Joiner and the standardized
// variation selectors that Indic, CJK and mathematical text use, removing
// them only inside emoji sequences, and [ContainsEmojiWith] detects under
// the same options.
//
// [SanitizeBytes] and [ContainsEmojiBytes] (v1.3.0) take a []byte and return
// the input itself, without allocating, when there is nothing to change.
// Emoji scans are linear in the input; a custom replacement key or allowed
// emoji adds a factor of its length. Text with no emoji codepoint, and no
// whitespace to normalize when NormalizeWhitespace is on, costs one byte
// scan and no allocation. [UnicodeVersion] names the Unicode release the
// emoji ranges were checked against.
//
// # Emoji substitution
//
// [Replace] substitutes mapped sequences and removes recognized unmapped emoji.
// [DefaultReplacements] provides the built-in text map; [ReplaceCount],
// [FindAll], and [FindAllMapped] provide reporting helpers.
//
//	repl := demojify.DefaultReplacements()
//	clean := demojify.Replace(text, repl)
//
// # File and directory scanning
//
// [ScanFile], [ScanDir], and [ScanDirContext] return a [Finding] for each
// file whose content would change; [ScanDirFunc] passes each one to a
// callback instead, so findings do not accumulate on large trees. The walk is
// sequential, on the calling goroutine. [FindMatchesInFile] and
// [ScanConfig.CollectMatches] add per-occurrence [Match] detail.
// [SanitizeFile], [ReplaceFile], [WriteFinding], and [FixDir] provide
// permission-preserving file updates. Use [DefaultScanConfig] as a starting
// point and adjust its filters for the repository being scanned.
//
// # CLI
//
// A standalone command-line tool is provided at
// github.com/nicholashoule/demojify-sanitize/cmd/demojify.
// Install v1 with:
//
//	go install github.com/nicholashoule/demojify-sanitize/cmd/demojify@v1.3.0
//
// See the cmd/demojify package documentation for the full CLI reference,
// including modes, flags, exit codes, and JSON output.
package demojify
