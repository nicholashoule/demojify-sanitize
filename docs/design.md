# Design Rationale

This document explains the key design decisions behind `demojify-sanitize`.
It is intended for contributors, enterprise evaluators, and developers of web
applications or APIs who use AI agents and need to understand how the module
audits, detects, and fixes content issues before they reach production.

## Zero-dependency policy

The library imports only Go standard-library packages. It has no third-party
runtime dependencies.

**Why:** Every dependency in a shared library becomes a transitive dependency
for every project that imports it. In enterprise environments this creates
supply-chain audit burden, license-compatibility concerns, and upstream breakage
risk. Because all required operations (regex matching, string replacement,
trimming) are available in the stdlib, there is no benefit to accepting those
costs.

The policy is enforced by the absence of any `require` block in `go.mod`.

## Compiled package-level regexes

All `regexp.MustCompile` calls are `var` declarations at package scope, never
inside functions. Since v1.3.0 the only production pattern is `emojiRE`, the
definition of what counts as emoji; matching runs on a table read from it
(see "Emoji matching" below), and `Normalize` is a single pass with no regexp.

**Why:** Compiling a regex is relatively expensive. Compiling inside a function
means paying that cost on every call. Package-level `var` declarations run once
at program init — effectively free after that. `MustCompile` (rather than the
error-returning `Compile`) is safe here because the patterns are literals known
at compile time; a panic at init is preferable to silently carrying a nil regex
into production.

## Emoji matching: one class, a derived table

`emojiRE` is a single character class, so a match is always one codepoint.
At init its class is parsed back out of the compiled pattern into a
`unicode.RangeTable` and the set of UTF-8 lead bytes its codepoints start
with. Every scan skips bytes that cannot start an emoji codepoint and looks
up only the rest.

**Why:** the regexp engine costs about ten nanoseconds per byte even on plain
ASCII, `ReplaceAllString` copies its input when nothing matches, and
`FindAllStringIndex` allocates per match. Asking it "is there an emoji
here?" at each position searched the rest of the input, which made
`Replace` and the scanner's match walk quadratic. The table answers in
constant time per rune, leaves clean text untouched, and removes in one
buffer.

**Why the regexp stays:** it is the readable definition the docs and the
range table mirror, and the oracle the fast paths are tested against.
Deriving the table from it, rather than writing a second copy of the
ranges, means an edit to one cannot miss the other; the internal tests then
check the table against the regexp for every codepoint and fuzz each removal
mode against the regexp-based code it replaced. Numbers:
[performance.md](performance.md).

## Error model

The pure string functions have signatures such as `func(string) string` or
`func(string) bool`; `Sanitize` additionally accepts an `Options` value. They
do not return errors because their in-memory transformations cannot fail.

**Why:** The operations performed -- table lookups, slicing and string
building -- cannot fail on any input; invalid UTF-8 passes through byte for
byte. Forcing callers to check an error that can never occur adds noise with
no benefit. If a regex were malformed, `MustCompile` panics at init, catching
the defect at development time rather than silently degrading at runtime.

APIs that perform file, stream, JSON, or directory operations return errors,
since those can fail for reasons outside the library's control (permissions,
missing paths, cancellation, invalid JSON): `SanitizeFile`, `SanitizeReader`,
`SanitizeJSON`, `ReplaceFile`, `ScanDir`, `ScanDirContext`, `ScanDirFunc`,
`ScanFile`, `FindMatchesInFile`, `WriteFinding`, and `FixDir`.

## Pipeline order in `Sanitize`

Steps run in this fixed order:
1. Emoji removal (`Demojify`)
2. Whitespace normalization (`Normalize`)

**Why:** Emojis are removed first. An emoji adjacent to text leaves behind a
space; normalization cleans those up as a final pass rather than requiring each
step to tidy up after itself.

## External test package (`package demojify_test`)

Test files use `package demojify_test`, not `package demojify`, except the
few that check an unexported fast path against its reference implementation
(`emojitable_test.go`, `normalize_internal_test.go`, `fuzz_test.go`,
`regression_test.go`, `scriptaware_test.go`).

**Why:** This enforces testing through the public API, the same surface
that callers use. It catches cases where a function works internally but the
exported contract is wrong. It also means the test files serve as living
documentation of correct usage. The internal tests exist because their
oracle (the regexp, the pre-v1.3.0 pipelines) is unexported.

## Intentional Unicode exclusions

The library's contract is to remove *decorative* emoji, not all non-ASCII
characters: legal signs, technical arrows and every writing system are left
alone, because they carry meaning. The Unicode emoji data is the authority
for what counts as emoji. The exact kept set, and the reason for each entry,
is in [unicode-coverage.md](unicode-coverage.md#what-is-intentionally-not-removed).

## Script-aware removal

`emojiRE` matches one codepoint at a time, which is what keeps it fast and
simple, but it cannot tell a Zero Width Joiner inside an emoji sequence from
one inside a Hindi word, or a variation selector after an emoji from one
after a CJK ideograph. `Options.ScriptAware` (v1.1.0) decides those two
from their neighbors: a joiner goes only when an emoji is on either side,
and a standardized variation selector (U+FE00-U+FE0D) only when it follows
an emoji. The rule table is in
[unicode-coverage.md](unicode-coverage.md#script-aware-removal-optionsscriptaware-v110).

**Why opt-in:** v1 promises that default behavior does not change in a minor
release, and a CI gate built on `ContainsEmoji` must not start passing files
it used to flag. The option is additive; with it off, every function returns
exactly what v1.0.0 returned, and a differential test against v1.0.0 found
no difference over 200,000 random inputs across the existing option sets.

**Allowed emoji:** `AllowedEmojis` protects each allowed occurrence (longest
first, leftmost, never overlapping) by marking its bytes in place, with or
without the option. Before v1.2.0 the default path swapped each occurrence
for a placeholder and restored it afterwards; input that already held the
placeholder characters corrupted the output. Marking also keeps the emoji
visible to the script-aware neighbor checks, so a joiner after an allowed
emoji is still classified by the emoji.

**Cost:** with the option on, removal looks one rune each side of a joiner
or selector; everything else is the same scan. `ContainsEmojiWith` answers
from the byte scan alone when the text holds no emoji codepoint, and
otherwise compares the removal's result with the input.

## File scanner

`ScanConfig` provides three exemption axes -- directories (`SkipDirs`), files
(`ExemptFiles`), and suffixes (`ExemptSuffixes`) -- plus a binary/minified
denylist (`SkipExtensions`), an extension allowlist (`Extensions`), a size
guard (`MaxFileBytes`), an optional `Replacements` map (substitutes as `Replace`
does instead of running `Sanitize` per file when set, still honoring
`Options.ScriptAware`), and a `CollectMatches` flag (populates
`Finding.Matches` with per-occurrence detail). `DefaultScanConfig` returns
safe defaults for a typical Go module repo. The scanner reuses the same
`Options` struct and `Sanitize` pipeline that callers already know, keeping
the API surface consistent.

**Why CRLF line endings are preserved:**
The scanner internally normalizes `\r\n` to `\n` before running inline-space
cleanup, because the line-by-line comparison and space collapse must treat
all platforms consistently. After cleanup, the original line-ending convention
is restored: if the source file used `\r\n`, the output uses `\r\n`. This
ensures that removing emoji from a Windows-native file does not silently convert
it to LF line endings, which would produce noisy git diffs unrelated to the
actual emoji changes. With `NormalizeWhitespace` a file also keeps its final line
break: `Normalize` trims a string at both ends, but a text file without a final
newline is one that editors, formatters and `.editorconfig` rules then report.
A file counts as CRLF only when every line break is `\r\n` -- a stray bare
`\r` or `\n` marks the file as mixed, and mixed files are left with LF so the
scanner never spreads `\r\n` beyond the file's own convention.

**Why links to directories are skipped:**
A link to a file is scanned, but a link to a directory is not followed: its
target is usually scanned under its own path, and a link to a parent would loop.
Such links, links that are broken or lead back to themselves, named pipes,
sockets and devices are skipped, because none holds a file to check, and one of
them must not fail the scan of a whole tree or, for a pipe, block it forever. A
file that exists but cannot be read is still an error. The root is the
exception: it was named, so a link to a directory is followed there and nothing
about it is skipped silently.

**Why only the command reads `.editorconfig`:**
A rewrite that ignores the project's own whitespace rules is undone by the next
editor or formatter, or breaks a Markdown line, so the `demojify` command follows
the three properties a rewrite can violate. The library has no option for it: it
is used in applications and on form input, where a file above the caller's root
must not be looked for, let alone change a result. The code is in
`internal/editorconfig`, and the command passes it to the scanner in the context
under a key no other module can name. Functions that take a string never read a
file at all.

It decides how a file is rewritten, never whether an audit reports it. The files
come from the tree being scanned, so they are untrusted: one is read only if it
is a regular file of at most 256 KiB, and it can change whitespace and nothing
else. Globs are matched by tracking reachable positions rather than by
backtracking or a compiled regexp, so a hostile pattern costs no more than its
length times the path's.

**Why the cleanup is scoped to the spaces beside an emoji:**
An emoji is usually written with a space of its own, so removing one leaves a
space too many: at the start of a line it becomes indentation, inside quotes it
changes a string. That space is the tool's to remove. The rest of the line is
not: up to v1.3.0 every run of spaces on the line was collapsed, which undid
alignment and changed strings in code. `closeGaps` therefore works from the
positions where something was removed or replaced, not by comparing lines, and
touches only the spaces that meet there. Which of them stays depends on the
character on either side; quotes and Markdown marks look the same on both, so
they are counted along the line to tell an opening one from a closing one.

**Why the cases are a page:** [spacing.md](spacing.md) lists each case with its
result, and the tests run that page. A description that is executed cannot drift
from the code, and a checksum per table keeps a released result from changing
by accident.

## Substitution pipeline

The `Replace` family of functions (`Replace`, `ReplaceFile`, `ReplaceCount`,
`FindAllMapped`, `FindMatchesInFile`) addresses a common pattern: rather than
silently removing emoji, callers want to map them to readable text equivalents
(e.g., `[PASS]`, `WARNING`, `->`) so that context is preserved in plain-text
output.

**Why `Replace` is a single position-aware scan:**
`Replace` walks the input left to right once. At each position it tries the
replacement keys longest-first; if none match, it checks for an unmapped emoji
codepoint (stripped) and otherwise copies the input byte through. This design
has three consequences that a find-and-replace pipeline cannot deliver:

1. **Unmapped emoji are still removed.** The replacement map is curated and
   finite; inputs may contain emoji outside it -- especially supplementary
   block emoji (U+1F000–U+1FAFF) added in recent Unicode versions. The scan
   strips them in the same pass, so callers get a clean string regardless of
   whether every codepoint was in their map.
2. **Replacement values are emitted verbatim.** A value is never re-scanned
   for emoji, so identity mappings (key == value) preserve the mapped
   codepoints exactly -- the documented way to keep specific codepoints during
   replacement-based scans.
3. **Only substituted tokens collapse.** Because the scan knows which output
   spans came from substitution, runs of adjacent repeated emoji collapse to a
   single token without ever touching literal input text that happens to equal
   a replacement token. The earlier whole-output collapse corrupted emoji-free
   documents that legitimately contained repeated token text such as
   `[WARNING] [WARNING]` in example CLI output.

**Why longest-key matching is required:**
Many emoji appear in both a bare form (e.g., U+26A0 WARNING SIGN) and a
variation-selector form (U+26A0 U+FE0F). If the bare codepoint were matched
first, the variation selector U+FE0F would remain and be stripped as a
residual, leaving a stray space or no-op character. Trying keys in descending
byte-length order at each position (the same greedy walk used by
`FindAllMapped`) ensures multi-codepoint sequences are always consumed
atomically.

**Why the scanner's substitution honors `ScriptAware` and `Replace` does not:**
`Replace`, `ReplaceFile` and `ReplaceCount` take no `Options`, and their
stable v1 signatures keep the default rules. `ScanConfig` does carry
`Options`, and `SafeScanConfig` promises script-aware removal; when the
`Replacements` path of the walk ignored it (before v1.2.0), the CLI's `-sub`
turned a Devanagari half-form into the conjunct. The walk's strip step and
its match builder now apply the same rule as `Sanitize` (behavior:
[unicode-coverage.md](unicode-coverage.md#substitution-vs-stripping)), and
`FuzzReplacerScriptAware` checks that, where no mapped key occurs, the scan
strips and reports exactly what emoji removal with the same setting strips.

**Why `DefaultReplacements()` returns a copy:**
A shared global map is not safe for concurrent mutation. Returning a fresh
copy on every call lets each caller add, remove, or override entries without
affecting other goroutines or call sites. The copy cost is negligible (280
entries) compared to the I/O in `ReplaceFile` or the regex in `Demojify`.

**Why run collapsing skips tokens shorter than 4 characters:**
Several emoji in `DefaultReplacements()` map to short ASCII sequences: `/`
(U+2797 heavy division sign), `-` (U+2796 heavy minus), `*` (U+2022 bullet),
`o` (U+25CB white circle), `->` (U+2192 rightwards arrow). Two of those can
land adjacent in perfectly normal output (an arrow next to a bullet), and
deduplicating short sequences is far more likely to corrupt meaning than to
remove clutter. Only tokens of 4 or more bytes (e.g., `[FAIL]`, `[WARNING]`,
`WARNING`, `[DEPLOY]`) are label-like quantities where an adjacent repeat is
redundant, and even those collapse only when the run's last member was
produced by substitution -- literal input text is never removed.

## Writing files back

Every write-back (`WriteFinding`, `FixDir`, `SanitizeFile`, `ReplaceFile`)
writes a same-directory temp file, flushes it, gives it the original file's
permissions, and renames it over the target.

**Why a temp file and a rename:**
Writing directly to the target file leaves a window where a crash or
interruption would produce a truncated file. Writing to a sibling temp file
and then calling `os.Rename` means the file is either fully updated or fully
unchanged.

**Why links are resolved by the caller, not the write:** a rename replaces a
link with a regular file and leaves its target as it was. `FixDir` and the CLI
resolve the link first and write its target, but only inside the directory
scanned: a link in an untrusted tree must not direct a write elsewhere.
`WriteFinding`, `SanitizeFile` and `ReplaceFile` know no such directory, so they
write to exactly the path given. A file and a link to it are two findings for
one file; the second write finds the cleaned content in place and is not an
error.

**Why a write is refused when the file changed:** every write-back
(`WriteFinding`, `FixDir`, `SanitizeFile`, `ReplaceFile`) carries the content
it read. Once the temp file is complete, and just before the rename, the
target is read again (at most one byte past the expected length) and compared;
if another writer changed it in between, nothing is renamed, the temp file is
removed, and the error wraps `ErrFileChanged`. Before v1.2.0 a `Finding` held
across an edit overwrote the edit with content cleaned from the stale copy.
The check narrows that window to the compare-and-rename; it cannot close it on
a filesystem without a compare-and-swap rename.

On POSIX systems `rename(2)` is atomic and replaces the destination in a
single filesystem operation. On Windows, Go 1.24+ (the minimum version for
this module) implements `os.Rename` via `MoveFileEx` with
`MOVEFILE_REPLACE_EXISTING`, which replaces the destination file but is **not**
guaranteed to be atomic by the Windows kernel -- a crash during the move could
theoretically leave the destination absent. In practice this is safe for
single-file replace-in-place on the same volume (the temp file is always
created in the same directory). Cross-volume renames are not attempted.

## Streaming sanitization

`SanitizeReader(r io.Reader, w io.Writer, opts Options) error` applies the
same pipeline as `Sanitize` line by line against an `io.Reader`, writing
results to an `io.Writer`. It is designed for streaming scenarios -- LLM token
streams, MCP transport payloads, HTTP chunked responses -- where buffering the
complete input is undesirable. All options (emoji removal, whitespace
normalization, allowed ranges/emojis) are honored per line.

The internal `bufio.Scanner` is configured with a 1 MiB per-line buffer
(`sanitizeReaderMaxTokenSize`). This accommodates minified JSON, base64-encoded
payloads, and long LLM output lines that would exceed the default 64 KiB scanner
limit. Lines longer than 1 MiB cause `bufio.ErrTooLong` to be returned.

## JSON sanitization

`SanitizeJSON(data []byte, opts Options) ([]byte, error)` sanitizes only the
string values within a JSON document, leaving keys, numbers, booleans, and null
untouched. It uses `json.Decoder` with `UseNumber` to preserve numeric precision,
and after decoding the first value it performs a second `Decode` into a
`json.RawMessage` to verify EOF is reached. Any second well-formed JSON value
(object, array, number, string, bool, null) returns `ErrMultipleJSONValues`;
trailing garbage that is not valid JSON (e.g., `{"a":1} trailing`) returns the
decoder's syntax error. Either way the caller only ever receives a single,
complete, structurally valid JSON document.

## Batch scan-and-fix

`FixDir(root string, cfg ScanConfig) (fixed, clean int, err error)` is the
write-side complement to `ScanDir`. It walks the directory tree at `root`,
applies the sanitization or replacement pipeline from `cfg`, and writes back
every changed file as described in [Writing files back](#writing-files-back).
It returns counts of fixed and already-clean files. Path-traversal protection
(via `filepath.EvalSymlinks` and `isInsideDir`) ensures no write target can
escape `root` through `..` components or symlinks.

**Why `FixDir` collects before writing:** a walk that fails part way writes
nothing, so a scan error never leaves a tree half fixed. The cost is memory:
a `Finding` holds its file twice (`Original` is what the stale-write check
compares against). `ScanDirFunc` (v1.3.0) runs the same walk but hands each
finding to a callback, which can write it back at once so findings never accumulate
([performance.md](performance.md#scanner-memory)).

`ScanConfig.MaxFileBytes` bounds the read itself, not only the size check: the
check reads the walk entry's own size, which for a symlink is the link's, so a
symlink to a large file used to pass it and be read whole. The bound covers
the binary sniff as well: with a limit under the 512-byte sniff window the
sniff itself shrinks, so the whole read is at most the limit plus the one
byte that shows the file is over it. Zero (or negative) still means no limit,
the stable v1 meaning; `DefaultScanConfig` and `SafeScanConfig` set
`DefaultMaxFileBytes` (1 MiB).

## Scope boundaries

The library intentionally does not:
- Parse or transform Markdown syntax
- Detect or remove profanity or sensitive content
- Perform language detection

**Why:** Each of these would require either external dependencies or significant
scope expansion that would dilute the library's focused purpose. Projects
needing those capabilities should compose this library with purpose-built tools.

