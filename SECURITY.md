# Security Policy

## Supported Versions

| Version | Supported |
|---------|-----------|
| 1.x | Yes |
| 0.x and older (legacy releases) | No |

## Scope

`demojify-sanitize` is a text-processing library with no network access, no
external dependencies, and no execution of user-supplied code.

The package has two distinct tiers with different attack surfaces:

**Pure text-processing functions** (`Demojify`, `ContainsEmoji`, `Normalize`,
`Sanitize`, `Replace`, and their `[]byte` forms): no file I/O. Input is an
in-memory string or byte slice. The attack surface is limited to Unicode
processing of caller-supplied data.

**Scanner functions** (`ScanDir`, `ScanFile`): perform filesystem reads and
directory walking via `os.ReadFile` and `filepath.WalkDir`. The attack surface
includes path traversal (callers should validate `ScanConfig.Root`), large or
binary files (mitigated by `ScanConfig.MaxFileBytes`, defaulting to 1 MiB), and
the same considerations as the text-processing tier. The
`demojify` command, not the library, also reads `.editorconfig` files, from the
parent directories of the files it rewrites, above the root too; they can change
only whitespace ([docs/design.md](docs/design.md#file-scanner)).

**Write-back functions** (`WriteFinding`, `SanitizeFile`, `ReplaceFile`,
`FixDir`): write sanitized content to filesystem paths. `FixDir` validates that
every resolved write target stays within the root directory, preventing path
traversal via `..` components or symlinks in `Finding.Path`; both the root and
each target are resolved through `filepath.EvalSymlinks` before comparison.
`WriteFinding`, `SanitizeFile`,
and `ReplaceFile` write to the exact path provided by the caller -- callers
processing untrusted input should validate paths before passing them to these
functions. All write-back functions replace files through a same-directory
temp file and refuse a file that changed since it was read (`ErrFileChanged`).
That refusal is best-effort stale-write detection, not a lock; the mechanism
and its limits are in [docs/design.md](docs/design.md#writing-files-back).

**Configuration:** a zero `Options` disables every step (stable v1 behavior), so
a caller that forgets to set it sanitizes nothing. Use `SanitizeSafe`,
`SafeOptions` or `SafeScanConfig` (v1.2.0), which always remove emoji.

Shared security properties:

- **Algorithmic complexity:** every emoji scan runs in time linear in its
 input (since v1.3.0). Through v1.2.0 the substitution and match-collection
 walks were quadratic, so a crafted input of a few hundred KiB could stall
 them for minutes ([affected functions](docs/performance.md#linear-time-on-untrusted-input));
 upgrade if you pass untrusted input to them. Replacement keys and
 `AllowedEmojis` strings are compared at each position, so their length
 multiplies the cost, and replacement values multiply the output: keep
 custom maps and allow lists short, and do not take them from untrusted
 input ([details](docs/performance.md#properties)). No regexp runs on input: the one pattern,
 which defines the emoji class, is compiled at init only to build a lookup
 table.
- **Memory exhaustion:** Passing extremely large strings causes memory use
 proportional to input size. Callers are responsible for applying input size
 limits appropriate to their environment before calling library functions.

## Reporting a Vulnerability

Please **do not open a public GitHub issue** for security vulnerabilities.

Report privately via
[GitHub Security Advisories](https://github.com/nicholashoule/demojify-sanitize/security/advisories/new)
or email the maintainer directly (see GitHub profile).

Include:
- Description of the vulnerability
- Minimal Go code sample to reproduce the issue
- Potential impact assessment

You can expect an initial response within 5 business days.

## Security Best Practices for Consumers

- Apply input size limits before calling library functions if processing
 untrusted input at scale.
- Keep your `go.mod` up to date to receive any future patches.
- Run `govulncheck ./...` in your own CI pipeline to detect transitive
 vulnerabilities in your dependency tree.