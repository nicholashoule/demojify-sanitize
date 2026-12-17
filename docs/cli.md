# demojify CLI Reference

`demojify` is a command-line tool for auditing a directory tree for emoji and
Unicode pictographic characters. It reports every occurrence with file, line,
and column, and can optionally rewrite affected files in place -- stripping
emoji, substituting them with readable text tokens, or normalizing redundant
whitespace.

## Installation

Build from source:

```sh
go build -o demojify ./cmd/demojify/
```

Or install directly:

```sh
go install github.com/nicholashoule/demojify-sanitize/cmd/demojify@v1.4.0
```

Or run without installing:

```sh
go run github.com/nicholashoule/demojify-sanitize/cmd/demojify@v1.4.0 [flags]
```

## Synopsis

```
demojify [flags]
demojify [flags] path ...
```

`demojify` has no subcommands; the operational mode is selected by flags.
Modes may be combined -- for example, `-sub -normalize` applies both
substitution and whitespace normalization in the same run.

## Flags

| Flag | Default | Description |
|------|---------|-------------|
| `-root <dir>` | `.` | Directory to scan. |
| `-exts <.go,.md>` | all files | Comma-separated extensions to scan. Leading dot optional (`-exts go,md` works). |
| `-skip <dirs>` | _(none)_ | Comma-separated directory names to skip in addition to the defaults (`.git`, `vendor`, `node_modules`). Trailing slash auto-appended. |
| `-fix` | `false` | Rewrite affected files in place after reporting. |
| `-sub` | `false` | Substitute emoji with text tokens instead of stripping. Implies `-fix`. |
| `-normalize` | `false` | Collapse redundant whitespace in all scanned files. Implies `-fix`. |
| `-quiet` | `false` | Suppress all output except write errors (stderr); rely on exit code only. |
| `-json` | `false` | Output findings as JSON to stdout (overrides `-quiet`). |
| `-version` | `false` | Print the module version and exit. |

## Paths

Paths after the flags are checked instead of `-root`: each a file, or a
directory to walk. Findings carry the path as given.

```sh
demojify README.md docs
demojify -fix README.md
```

The filters under [Default Scan Behavior](#default-scan-behavior), `-exts` and
`-skip` still apply, so neither `vendor/` nor a file inside it is checked even
when named; use `-root vendor` to check it.
A path that does not exist is an error. `dir/...` means `dir`, as in the `go`
command.

Put flags first. A flag after a path, and what follows it, is ignored with a
warning on stderr (none with `-quiet`); so are all paths when `-root` is given.
Through v1.3.0 every argument after the flags was ignored, without one.

## Modes

### Audit (default)

Scan the directory tree and report all findings without writing anything.

```sh
demojify -root .
demojify -root . -exts .go,.md
demojify -root . -skip dist,build
```

Walks the tree, prints a per-occurrence report for every file containing
emoji, and exits `1` if any are found, `0` otherwise.

**Output columns:** `line N col M: "<sequence>" -> "<replacement>"`

### Fix (`-fix`)

Strip emoji in place after reporting.

```sh
demojify -root . -fix
demojify -root . -exts .go,.md -fix
```

Rewrites each affected file without the recognized emoji-related codepoints,
keeping its permissions; a file edited after the scan read it is left alone
(how files are written: [design.md](design.md#writing-files-back)).

A symbolic link stays a link: the file it leads to is rewritten, if that file is
inside the directory scanned (the working directory, for a link named as a
[path](#paths)). Otherwise `-fix` reports an error and leaves both alone; name
the file itself to fix it.

The space an emoji needed goes with it, and the rest of the line stays as it is:

| Before | `-fix` | `-sub` |
|--------|--------|--------|
| `tests <emoji> pass` | `tests pass` | `tests [PASS] pass` |
| `<emoji> done` | `done` | `[PASS] done` |
| `"<emoji> ok"` | `"ok"` | `"[PASS] ok"` |
| `done <emoji>.` | `done.` | `done [PASS].` |

[spacing.md](spacing.md) has the rules and every case. CRLF files keep their
line endings ([why](design.md#file-scanner)).

### Substitute (`-sub`)

Replace emoji with text tokens instead of stripping them. Implies `-fix`.

```sh
demojify -root . -sub
demojify -root . -sub -json
```

Replaces each emoji with its text equivalent from `DefaultReplacements()`
(e.g., `[PASS]`, `[FAIL]`, `[DEPLOY]`, `->`). Emoji not present in the map
are stripped. Runs of adjacent identical emoji that map to the same token
collapse to a single token; literal text that happens to equal a token is
never altered.

### Normalize (`-normalize`)

Collapse redundant whitespace in every scanned file. Implies `-fix`.

> **Warning:** for prose, not code. It also collapses spaces inside strings,
> which can change what a program does, and undoes the alignment of code and
> tables. Limit it to prose, as below.

```sh
demojify -root docs -exts .md -normalize
demojify -root docs -exts .md -sub -normalize
```

Collapses runs of inline spaces and tabs to a single space, trims trailing
whitespace, and limits consecutive blank lines. Leading indentation on each
line is preserved, so nested Markdown lists and indented blocks keep their
structure. Line endings and the ends of lines follow the project's
[`.editorconfig`](#editorconfig).

Unlike `-fix`, it applies to the whole file, including lines with no emoji.

### EditorConfig

A rewrite follows the project's [`.editorconfig`](https://editorconfig.org)
(since v1.4.0), looked up from each file's directory through its parents until
one says `root = true`:

| Property | `-fix`, `-sub` (lines that held emoji) | `-normalize` (whole file) |
|----------|----------------------------------------|---------------------------|
| `trim_trailing_whitespace` | `false` keeps spaces at the end of the line | the same, on every line |
| `end_of_line` | not applied: the file keeps its own | `lf`, `crlf` or `cr` is written |
| `insert_final_newline` | not applied | `true` adds a missing newline |

Where it says nothing, a file keeps what it has: its final newline, its line
endings if they are all CRLF (mixed ones become LF), and in Markdown two or more
spaces at the end of a line, which are a line break. Other spaces at the end of
a line are trimmed.

Other properties are ignored. The file decides how demojify rewrites, never
what it reports: an audit gives the same result with or without one. Only the
command reads it; the Go library does not.

### Version (`-version`)

Print the version string and exit.

```sh
demojify -version
```

The version is read from the Go build info. A semver tag (e.g. `v1.0.0`)
is embedded only when the binary is installed from a published tagged
release (`go install ...@v1.4.0`). Builds from local source -- whether via
`go run`, `go build`, or `go install` without a version suffix -- report
`(devel)`.

## Exit Codes

| Code | Meaning |
|------|---------|
| `0` | No findings, or all findings fixed successfully |
| `1` | Emoji found without `-fix`, a write error occurred, `-root` does not exist / is not a directory, or a path does not exist |
| `2` | Unknown flag (flag parse error) |

## Default Scan Behavior

The CLI uses `SafeScanConfig()` (since v1.2.0; `DefaultScanConfig()` before), so emoji removal is script-aware in every mode, `-sub` included: a Zero Width Joiner or variation selector that shapes script text, such as the joiner in a Devanagari half-form, is kept and is not reported. It skips:

- **Directories:** `.git/`, `vendor/`, `node_modules/` (plus any added via
  `-skip`).
- **File suffixes:** `*_test.go`.
- **Binary / minified / compressed / media extensions** -- never scanned or
  rewritten, skipped before the file is even opened:
  - Minified assets and source maps: `.min.js`, `.min.css`, `.js.map`,
    `.css.map`
  - Compressed / archive: `.gz`, `.tgz`, `.bz`, `.bz2`, `.xz`, `.zst`,
    `.zip`, `.tar`, `.7z`, `.br`
  - Images: `.png`, `.jpg`, `.jpeg`, `.gif`, `.webp`, `.ico`, `.bmp`,
    `.svgz`
  - Fonts: `.woff`, `.woff2`, `.ttf`, `.otf`, `.eot`
  - Media: `.mp3`, `.mp4`, `.wav`, `.mov`, `.webm`, `.ogg`
  - Documents / compiled: `.pdf`, `.exe`, `.dll`, `.so`, `.dylib`,
    `.wasm`, `.class`, `.jar`

All other file types are scanned unless `-exts` restricts them. Remaining
binary files are auto-detected (NUL byte sniff in the first 512 bytes) and
skipped, and so are files larger than 1 MiB (`DefaultMaxFileBytes`; the limit
bounds the read itself, see [design.md](design.md#batch-scan-and-fix)).

A symbolic link to a file is scanned as that file. Links to directories (other
than `-root` itself), links that are broken or lead back to themselves, named
pipes, sockets and devices are skipped ([why](design.md#file-scanner)).

## Text Output

Each finding is printed to stdout:

```
[WARN] path/to/file.go
  line 12 col 5: "<emoji>" -> "(stripped)"
  line 34 col 1: "<emoji>" -> "[PASS]"
  [PASS] fixed 2 occurrence(s)
```

When no findings exist:

```
[PASS] no findings
```

Write errors go to stderr (even with `-quiet`):

```
  [FAIL] write path/to/file.go: <error>
```

## JSON Output

Pass `-json` to receive machine-readable output. All output becomes a single
JSON object on stdout; the text format (`[WARN]`, `[PASS]`) is suppressed
entirely, and `-json` overrides `-quiet`.

The envelope has one key, `findings`:

```json
{
  "findings": [
    {
      "path": "internal/status.go",
      "hasEmoji": true,
      "matches": [
        {
          "sequence": "<raw UTF-8 emoji>",
          "replacement": "[PASS]",
          "line": 12,
          "column": 5,
          "context": "// build result <raw UTF-8 emoji>"
        }
      ],
      "fixed": {
        "success": true,
        "count": 1
      }
    }
  ]
}
```

| Field | Type | Description |
|-------|------|-------------|
| `path` | string | Forward-slash file path, relative to `-root` or under the [path](#paths) given |
| `hasEmoji` | bool | Whether the file contains emoji |
| `matches` | array | Per-occurrence detail (omitted when empty) |
| `matches[].sequence` | string | Matched codepoint sequence (raw UTF-8) |
| `matches[].replacement` | string | Mapped substitute or empty string |
| `matches[].line` | int | 1-based line number |
| `matches[].column` | int | 0-based byte offset within the line |
| `matches[].context` | string | Full source line containing the match |
| `fixed` | object | Present only when `-fix` or `-sub` is set |
| `fixed.success` | bool | Whether the write-back succeeded |
| `fixed.count` | int | Number of occurrences fixed |
| `fixed.error` | string | Error message (omitted on success) |

When no findings exist the output is `{"findings":[]}` with exit code `0`.

**Stability:** the JSON output format is a stable, machine-readable API.
Downstream consumers should prefer `-json` over parsing the text format.

## Examples

Each mode above shows its own invocations. Combinations:

```sh
# CI gate: exit code only
demojify -root . -exts .go,.md -quiet

# See what is there, substitute in the same files, then verify
demojify -root . -exts .go,.md
demojify -root . -exts .go,.md -sub
demojify -root . -exts .go,.md
```

Full CI recipes: [ci.md](ci.md).

## Relationship to the Library API

The CLI is a thin wrapper around the library. The equivalent library calls:

| CLI flag combination | Library call |
|----------------------|--------------|
| `-version` | `runtime/debug.ReadBuildInfo()` (no library call) |
| (audit only) | `ScanDir(SafeScanConfig())` |
| `-fix` | `ScanDir(cfg)` + `WriteFinding(path, f)` |
| `-sub` | `ScanDir(cfg)` with `cfg.Replacements = DefaultReplacements()` + `WriteFinding(path, f)` |
| `-sub -normalize` | as `-sub`, plus `cfg.Options.NormalizeWhitespace = true` |
| `-skip dist,build` | `cfg.SkipDirs = append(cfg.SkipDirs, "dist/", "build/")` |
| `-json` | Same as audit; output wrapped in JSON envelope with `Finding`/`Match` fields |

In every row `cfg` starts from `SafeScanConfig()`, so the calls are
script-aware as described under [Default Scan Behavior](#default-scan-behavior);
`Replace` and `ReplaceFile`, which take no `Options`, are not.

## See Also

- [ci.md](ci.md) -- CI pipeline integration: GitHub Actions, GitLab CI, and test-based gates
- [git-hooks.md](git-hooks.md) -- pre-commit hook integration that runs these checks automatically
- [replacements.md](replacements.md) -- full `DefaultReplacements()` token reference
- [design.md](design.md) -- architecture and design decisions
