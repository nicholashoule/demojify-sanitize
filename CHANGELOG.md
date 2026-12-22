# Changelog

Notable changes are documented following [Keep a Changelog] and
[Semantic Versioning]. Earlier releases link to their release notes.

## [Unreleased]

### Changed

- Repository tooling: repogov is pinned to v0.10.0.

## [1.4.0]

Minor: a pre-commit hook, paths on the command line, and rewrites that respect a
project's formatting. The public API is the same, and so are the functions that
take a string. Audits report the same files as v1.3.0, but for the links and
pipes below.

A script that runs the CLI may notice that:

- `demojify src` checks only `src`, and a path that does not exist is an error.
- `-fix` exits 1 for a link to a file outside the directory scanned.
- `-fix`, `-sub` and `-normalize` write different spaces and line endings, as
  listed under Changed.

### Added

- A hook for [pre-commit](https://pre-commit.com), `demojify`, which checks the
  text files being committed
  ([docs/git-hooks.md](docs/git-hooks.md#pre-commit-framework)) (#42).
- `demojify path ...` checks the files and directories named instead of
  `-root`, with the same filters (#41).
- The CLI follows a project's `.editorconfig` when it rewrites a file:
  `trim_trailing_whitespace`, and with `-normalize` also `end_of_line` and
  `insert_final_newline` (#50). What is reported does not change, and the
  library does not read the file ([docs/cli.md](docs/cli.md#editorconfig)).
- [docs/spacing.md](docs/spacing.md): what happens to the spaces around an emoji,
  case by case. The tests run that page, and its results stay as released.

### Changed

- `-fix` takes the space of a removed emoji with it. It left one behind at the
  start of a line, inside quotes or brackets, and before punctuation (#51).
- `-fix` and `-sub` leave the rest of the line alone. They collapsed every run of
  spaces on it, which undid alignment and changed strings in code (#51).
- Rewriting a Markdown file keeps two or more spaces at the end of a line, which
  are a line break, unless `.editorconfig` says to trim them (#50).
- `-normalize` keeps a file's final newline, and its line endings if they are all
  CRLF. It removed the one and wrote LF, so nearly every file was rewritten. Set
  `end_of_line` in `.editorconfig` to choose a line ending (#48).
- `ScanDir` and `FixDir` do the same, without `.editorconfig`. So do `ScanFile`
  and `SanitizeFile` when `NormalizeWhitespace` is set, as `DefaultOptions` does.
- `-normalize` is documented as a tool for prose, not code: it collapses spaces
  inside strings too, as it always has.
- The examples report first, and those that rewrite name the files to rewrite.
  [docs/git-hooks.md](docs/git-hooks.md) shows how to choose them for the hook.
- Documentation, examples and the website pin `@v1.4.0`.

### Fixed

- The CLI no longer ignores paths after its flags: it scanned the whole of
  `-root` instead (#41). Commands that give `-root`, or no path, work as before;
  with `-root`, paths are still ignored, now with a warning.
- `ScanDir`, `ScanDirContext`, `ScanDirFunc`, `FixDir` and the CLI no longer
  fail on a tree that holds a link to a directory, a broken link (#44) or a
  link that leads back to itself (#47), nor hang on a named pipe. These are now
  skipped, as are sockets and devices.
- A scan root that is itself a link to a directory is scanned instead of
  failing.
- The CLI's `-fix`, `-sub` and `-normalize` no longer replace a link with a
  regular file (#45). They rewrite the file it leads to, or report an error
  when that is outside the directory scanned.
- `FixDir` and the CLI no longer report an error for a tree that holds both a
  file they fix and a link to it.

## [1.3.0]

Minor: a security fix, faster matching, and additive API. Output is
unchanged: fuzz tests compare the new matching and normalization with the
v1.2.0 implementations on arbitrary input, and every exported signature
stays as it was.

### Added

- `SanitizeBytes(b, opts)`: `Sanitize` for a byte slice. Returns `b` itself,
  without allocating, when nothing changes; never modifies `b`.
- `ContainsEmojiBytes(b, opts)`: `ContainsEmojiWith` for a byte slice,
  without converting it to a string.
- `ScanDirFunc(ctx, cfg, fn)`: the `ScanDirContext` walk, handing each
  finding to `fn` as its file is scanned instead of collecting them, so
  findings do not accumulate on large trees. `filepath.SkipAll` and `filepath.SkipDir`
  work as in `filepath.WalkDir`.
- `UnicodeVersion` (`"17.0"`): the Unicode release the emoji ranges were
  checked against. `TestUnicodeEmojiData` checks every emoji property in that
  release's data file (`testdata/emoji-data.txt`): every emoji with default
  emoji presentation is removed, and the emoji kept are exactly the
  documented ones. `scripts/emojidata.go` fetches the file for the next
  release.
- [docs/performance.md](docs/performance.md): throughput, allocations,
  concurrency and scanner memory, with benchmarks for clean and emoji-dense
  text and for trees of 1,000 and 10,000 files.
- Fuzz tests `FuzzIndexEmoji`, `FuzzRemoveEmoji` and `FuzzNormalize`, and
  examples for every new symbol.
- The project website (#38), with search metadata, link previews, a sitemap
  (#39), and a noindex 404 page.

### Changed

- Emoji matching uses a lookup table read from the emoji pattern at init
  instead of running the regexp, and text with no emoji codepoint is
  returned as is. On 1 MiB of emoji-dense Markdown, `Demojify` and `FindAll`
  run about 25 to 35 times faster, `Demojify` with one allocation instead of
  44. Text with no emoji codepoint costs a byte scan and no allocation in
  every detection and removal function (with whitespace normalization off,
  or nothing to normalize).
- `Normalize` is a single pass: about 8 times faster on 1 MiB, with one
  allocation instead of about 24,500, and none for text that is already
  normalized. `Sanitize` with `DefaultOptions` is about 13 times faster.
- Documentation, examples and the website pin `@v1.3.0`.
  [docs/unicode-coverage.md](docs/unicode-coverage.md) lists every emoji kept
  (the text-default symbols U+203C, U+2049, U+2194-U+2199, U+21A9-U+21AA and
  U+2328, and the keycap bases, besides the legal signs), explains how flags,
  skin tones and keycaps are handled, and documents the Unicode update
  procedure. The docs no longer repeat each other: each topic has one home,
  and the rest link to it. The README gains an Errors table
  (`ErrFileChanged`, `ErrMultipleJSONValues`), and
  [docs/compliance/EMOJI_AUDIT.md](docs/compliance/EMOJI_AUDIT.md) is
  reviewed and corrected.
- The [driver example](docs/examples/driver/main.go) starts from the
  recommended configuration, covers the v1.3.0 API and the stale-write check,
  prints ASCII only, and cleans up its files on failure too; a test runs it,
  in CI as well.
- Line endings are LF everywhere, set by a canonical `.gitattributes` (#37).
- Repository tooling: `tools/site` checks that the site's links into the
  repository name existing files and that the 404 page links absolutely;
  repogov is pinned to v0.9.0.

### Fixed

- The auto-fix hook in [docs/git-hooks.md](docs/git-hooks.md), and the
  repository's own pre-commit hook, re-staged with `git add -u`, which also
  staged unrelated work left unstaged. The example now stops for review, and
  the repository hook re-stages only the staged files the substitution
  changed, passing file names to git literally.
- `SECURITY.md` said all matching was linear-time regexp matching; it now
  describes the quadratic paths below and their fix.

### Security

- `Replace`, `ReplaceCount`, `ReplaceFile`, and `ScanDir`/`FixDir` with
  `ScanConfig.Replacements` or `CollectMatches` (the CLI sets
  `CollectMatches` on every run, and `Replacements` for `-sub`) took time
  quadratic in the input: at each position the emoji check searched the rest
  of the input. `ReplaceCount` on 64 KiB of ASCII ending in one emoji took
  about 20 seconds, and on a 1 MiB file (`DefaultMaxFileBytes`) over an hour,
  so a crafted string could tie up a service calling these functions on its
  input. Each walk is now linear in the input: the same 1 MiB takes
  milliseconds with `DefaultReplacements`. Custom keys and `AllowedEmojis`
  strings are still compared at each position, so keep them short.
  `linear_test.go` guards it.

## Earlier releases

- [1.2.0]
- [1.1.0]
- [1.0.0]
- Legacy, unsupported ([SECURITY.md](SECURITY.md)): [0.10.1], [0.10.0],
  [0.9.0], [0.8.0], [0.7.3], [0.7.2], [0.7.1], [0.7.0], [0.6.0], [0.5.0],
  [0.4.0], [0.3.0], [0.2.4], [0.2.3], [0.2.2], [0.2.1], [0.2.0], [0.1.0]

[Keep a Changelog]: https://keepachangelog.com/en/1.1.0/
[Semantic Versioning]: https://semver.org/spec/v2.0.0.html
[Unreleased]: https://github.com/nicholashoule/demojify-sanitize/compare/v1.4.0...HEAD
[1.4.0]: https://github.com/nicholashoule/demojify-sanitize/compare/v1.3.0...v1.4.0
[1.3.0]: https://github.com/nicholashoule/demojify-sanitize/compare/v1.2.0...v1.3.0
[1.2.0]: https://github.com/nicholashoule/demojify-sanitize/releases/tag/v1.2.0
[1.1.0]: https://github.com/nicholashoule/demojify-sanitize/releases/tag/v1.1.0
[1.0.0]: https://github.com/nicholashoule/demojify-sanitize/releases/tag/v1.0.0
[0.10.1]: https://github.com/nicholashoule/demojify-sanitize/releases/tag/v0.10.1
[0.10.0]: https://github.com/nicholashoule/demojify-sanitize/releases/tag/v0.10.0
[0.9.0]: https://github.com/nicholashoule/demojify-sanitize/releases/tag/v0.9.0
[0.8.0]: https://github.com/nicholashoule/demojify-sanitize/releases/tag/v0.8.0
[0.7.3]: https://github.com/nicholashoule/demojify-sanitize/releases/tag/v0.7.3
[0.7.2]: https://github.com/nicholashoule/demojify-sanitize/releases/tag/v0.7.2
[0.7.1]: https://github.com/nicholashoule/demojify-sanitize/releases/tag/v0.7.1
[0.7.0]: https://github.com/nicholashoule/demojify-sanitize/releases/tag/v0.7.0
[0.6.0]: https://github.com/nicholashoule/demojify-sanitize/releases/tag/v0.6.0
[0.5.0]: https://github.com/nicholashoule/demojify-sanitize/releases/tag/v0.5.0
[0.4.0]: https://github.com/nicholashoule/demojify-sanitize/releases/tag/v0.4.0
[0.3.0]: https://github.com/nicholashoule/demojify-sanitize/releases/tag/v0.3.0
[0.2.4]: https://github.com/nicholashoule/demojify-sanitize/releases/tag/v0.2.4
[0.2.3]: https://github.com/nicholashoule/demojify-sanitize/releases/tag/v0.2.3
[0.2.2]: https://github.com/nicholashoule/demojify-sanitize/releases/tag/v0.2.2
[0.2.1]: https://github.com/nicholashoule/demojify-sanitize/releases/tag/v0.2.1
[0.2.0]: https://github.com/nicholashoule/demojify-sanitize/releases/tag/v0.2.0
[0.1.0]: https://github.com/nicholashoule/demojify-sanitize/releases/tag/v0.1.0
