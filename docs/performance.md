# Performance

How `demojify-sanitize` behaves on large inputs and large trees: throughput,
allocations, concurrency, and scanner memory, with the benchmarks behind each
claim and the commands to reproduce them.

## Properties

Matching scans bytes against a lookup table read from the emoji pattern
(the mechanism and why: [design.md](design.md#emoji-matching-one-class-a-derived-table)).
Three properties follow:

- **Linear time.** Every emoji scan is linear in the input length, including
  the per-position walks of `Replace`, `ReplaceCount`, `ReplaceFile`, and the
  scanner's `Replacements` and `CollectMatches` paths. A replacement key or
  an `AllowedEmojis` string is also compared wherever it could start, which
  adds a factor of its length: with `DefaultReplacements`, whose keys are a
  few bytes, the cost is linear, but a custom key that grows with the input
  makes it quadratic, and `Replace` output grows with the replacement
  values. Keep custom keys, allow lists and values short, and out of
  untrusted hands.
- **Clean input is free.** Text with no emoji codepoint, and no whitespace to
  normalize when `NormalizeWhitespace` is on, is returned as is, with no
  allocation (see [Allocations](#allocations)).
- **Removal allocates once.** The result is built in one buffer, however
  many emoji the text holds.

## Throughput

1 MiB inputs, v1.2.0 against v1.3.0 on the same machine (Intel Core Ultra 7
256V, Windows 11, Go 1.26). Absolute numbers vary by machine; compare ratios.
The emoji-dense input is the generated Markdown of `BenchmarkLarge*`.

| Operation (1 MiB) | v1.2.0 | v1.3.0 |
|---|---|---|
| `Demojify`, emoji-dense Markdown | 52 MB/s, 44 allocs | 1,850 MB/s, 1 alloc |
| `FindAll`, emoji-dense Markdown | 68 MB/s, 22,266 allocs | 1,727 MB/s, 11 allocs |
| `Normalize`, emoji-dense Markdown | 47 MB/s, 24,529 allocs | 385 MB/s, 1 alloc |
| `Sanitize` with `DefaultOptions`, emoji-dense Markdown | 25 MB/s, 24,635 allocs | 330 MB/s, 2 allocs |
| `ReplaceCount` with `DefaultReplacements`, emoji-dense Markdown | 0.33 MB/s | 88 MB/s |
| `SanitizeSafe`, clean ASCII | about 110 MB/s | 2,500 to 3,700 MB/s, 0 allocs |
| `SanitizeSafe`, clean text with dashes and curly quotes | about 110 MB/s | about 1,400 MB/s, 0 allocs |

Typographic punctuation (U+2014, U+201C, U+2026) shares its UTF-8 lead byte
with many emoji, so such text is decoded rune by rune instead of skipped; it
is still allocation-free.

### Linear time on untrusted input

Through v1.2.0, the per-position emoji check searched the rest of the input
for a match, so `Replace`, `ReplaceCount`, `ReplaceFile`, and the scanner with
`Replacements` or `CollectMatches` (the CLI sets both for `-sub`) took time
quadratic in the input. `ReplaceCount` on 64 KiB of ASCII ending in one emoji
took 21.5 seconds; on 1 MiB, the `DefaultMaxFileBytes` limit, it would take
over an hour. v1.3.0 does it in about 4 ms with `DefaultReplacements`.
Callers that pass untrusted input to those functions should upgrade. `linear_test.go` runs each path on 1 MiB
under a deadline so the regression cannot return.

## Allocations

| Input | Allocations | Functions |
|---|---|---|
| No emoji codepoint | 0 | `Demojify`, `ContainsEmoji`, `ContainsEmojiWith`, `CountEmoji`, `FindAll`, `BytesSaved`, `SanitizeSafe`, `ContainsEmojiBytes`; `Sanitize` and `SanitizeBytes` without `NormalizeWhitespace` |
| No emoji codepoint, whitespace already normalized | 0 | `Normalize`; `Sanitize` and `SanitizeBytes` with `NormalizeWhitespace` |
| Emoji to remove | 1, the result | `Demojify`, `Sanitize` without `NormalizeWhitespace` |
| Whitespace to normalize | 1 per rewrite | `Normalize`; with emoji to remove too, `Sanitize` makes 2 |

`TestCleanInputDoesNotAllocate` and `TestEmojiDenseInputAllocatesOnce` in
[bytes_test.go](../bytes_test.go) pin these counts.

For raw buffers, `SanitizeBytes` returns `b` itself when nothing changes, so a
pipeline whose input is usually clean pays only a byte scan per buffer:

```go
opts := demojify.SafeOptions()
for _, buf := range buffers {
	buf = demojify.SanitizeBytes(buf, opts) // the same slice when clean
	send(buf)
}
```

A buffer that does change is converted once and returned as a new slice; `b`
is never modified.

## Concurrency

- **No function starts a goroutine.** All work runs on the calling goroutine.
- **Text functions are safe for concurrent use.** Package state (the compiled
  patterns and the lookup tables) is read-only after init. The `Replace`
  family is safe provided the map is not mutated concurrently
  (`DefaultReplacements` returns a fresh copy; see
  [design.md](design.md#substitution-pipeline)).
- **File functions are safe on different paths.** Two writers to the same file
  are detected only best-effort, as `ErrFileChanged`.
- **The scanner is sequential.** `ScanDir`, `ScanDirContext`, `ScanDirFunc`
  and `FixDir` walk with `filepath.WalkDir` on the calling goroutine, one file
  at a time, in lexical order, so results are deterministic. `ScanDirFunc`
  calls its callback on that goroutine.

There is no worker pool, by design. A scanned file costs about 45 to 75
microseconds on the reference machine with a warm file cache, almost all of
it opening and reading the file; the text work is a few microseconds. The walk order, and the way
the walk stops (an error, `filepath.SkipDir`, `filepath.SkipAll`, a canceled
context), are defined by the sequential walk. To read in parallel, run one
scan per subtree, each in its own goroutine:

```go
subs := []string{"cmd", "internal", "docs"}
errs := make([]error, len(subs)) // one slot per goroutine: no lock needed
var wg sync.WaitGroup
for i, sub := range subs {
	wg.Add(1)
	go func() {
		defer wg.Done()
		cfg := demojify.SafeScanConfig()
		cfg.Root = sub // Finding.Path is relative to sub
		errs[i] = demojify.ScanDirFunc(ctx, cfg, report) // report must be safe for concurrent use
	}()
}
wg.Wait()
```

## Scanner memory

A `Finding` holds its file twice: `Original`, which `WriteFinding` compares
with the file on disk to refuse a stale write, and `Cleaned`. `Match.Context`
strings are slices of `Original`, so `CollectMatches` adds only the `Match`
values. Clean files are never kept.

| Function | Holds until it returns | Peak |
|---|---|---|
| `ScanDir`, `ScanDirContext` | every finding | about twice the size of all changed files, plus their `Matches` |
| `FixDir` | every finding, then writes them | as `ScanDir` |
| `ScanDirFunc` | one finding at a time | about twice the largest changed file, plus its `Matches` and what the callback keeps |

Every scan also holds what `filepath.WalkDir` holds: the sorted entries of
each directory on the current path. A directory with a very large number of
entries costs memory in proportion to them, however small its files are.

`ScanConfig.MaxFileBytes` caps each file (`DefaultMaxFileBytes`, 1 MiB, in
both presets). To fix a large tree without findings accumulating, write back
from the callback instead of calling `FixDir` (why `FixDir` collects first:
[design.md](design.md#batch-scan-and-fix)):

```go
err := demojify.ScanDirFunc(ctx, cfg, func(f demojify.Finding) error {
	_, err := demojify.WriteFinding(filepath.Join(cfg.Root, filepath.FromSlash(f.Path)), f)
	return err // or record it and return nil to keep going
})
```

The CLI collects with `ScanDir` for the same reason as `FixDir`: its report,
JSON output and exit status cover every finding, and `-fix` writes only after
the walk completes.

## Large trees

`BenchmarkScanDirTree` scans source-like files of about 2 KB spread over 100
directories, with 5% or all of them holding an emoji, after one warm-up scan.
`retained-MB` is the heap still held once the call returns.

| Files | Changed | `ScanDir` per file | `ScanDir` retained | `ScanDirFunc` per file | `ScanDirFunc` retained |
|---:|---:|---:|---:|---:|---:|
| 1,000 | 5% | 46 us | 0.1 MB | 46 us | 0 MB |
| 1,000 | 100% | 68 us | 4.0 MB | 75 us | 0 MB |
| 10,000 | 5% | 54 us | 2.0 MB | 50 us | 0.06 MB |
| 10,000 | 100% | 62 us | 40.1 MB | 64 us | 0 MB |

Time per file stays flat as the tree grows; retained memory grows with the
changed bytes for `ScanDir` and stays near zero for `ScanDirFunc`.

A 50,000-file tree of the same files, 5% changed, took 2.6 seconds to scan
with a warm cache (52 us per file) and 30.6 seconds on the first scan after
the files were written, when Windows was still opening each new file for the
first time (antivirus included). Cold-cache cost depends on the platform and
filesystem far more than on this module.

## Reproducing

```sh
go test -run '^$' -bench . -benchmem .                                # every benchmark
go test -run '^$' -bench 'BenchmarkCleanText|BenchmarkSanitizeBytes' .  # clean-input fast path
go test -run '^$' -bench BenchmarkScanDirTree -benchtime 3x .          # large trees, slow to set up
```

To compare with a release, run the same `BenchmarkLarge*` benchmarks in a
checkout of its tag on the same machine.
