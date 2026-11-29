# Git Hooks Integration

Integrate `demojify-sanitize` into a Git pre-commit hook to catch emoji before
code is committed. No third-party frameworks required.

## Getting the CLI

The hooks below run a `demojify` binary from `.git/hooks/`. Build it from this
repository so the hook never fetches remote code:

```sh
go build -o .git/hooks/demojify ./cmd/demojify
```

To use a published release instead, either install it and copy the binary
into `.git/hooks/` ([cli.md](cli.md#installation)), or replace
`"$root/.git/hooks/demojify"` in the hooks with
`go run github.com/nicholashoule/demojify-sanitize/cmd/demojify@v1.3.0`. Pin the
tag so every developer runs the same release.

## The hook

Audits the working tree; when emoji are found it substitutes them in the
working tree and blocks the commit so the rewrite can be reviewed. For an
audit-only hook that just blocks, delete the `|| { ... }` block.

```sh
#!/bin/sh
# .git/hooks/pre-commit
root="$(git rev-parse --show-toplevel)"
"$root/.git/hooks/demojify" \
  -root "$root" \
  -exts .go,.md \
  -quiet || {
    echo "ERROR: emoji found -- substituted in the working tree; review, stage and re-commit:"
    "$root/.git/hooks/demojify" -root "$root" -exts .go,.md -sub
    exit 1
  }
```

Exit 1 blocks the commit; exit 0 allows it. Do not re-stage with `git add -u`:
it also stages every unrelated tracked change, including work deliberately
left unstaged. To re-stage automatically, copy the `restage_changed` function
from [scripts/hooks/pre-commit](../scripts/hooks/pre-commit): it re-stages only
fully staged files the substitution changed and lists partially staged ones.

Make the hook executable after saving:

```sh
chmod +x .git/hooks/pre-commit
```

## Windows

Git for Windows ships `sh.exe`, which runs the hooks above unchanged. To write
the hook in PowerShell instead, save it as `scripts/hooks/pre-commit.ps1`:

```powershell
# scripts/hooks/pre-commit.ps1
$root = git rev-parse --show-toplevel
Set-Location $root

go run github.com/nicholashoule/demojify-sanitize/cmd/demojify@v1.3.0 -root $root -exts .go,.md
exit $LASTEXITCODE
```

Git requires the hook file itself to be a POSIX-style `sh` script, so use this
one-line shim as `.git/hooks/pre-commit` to delegate to it:

```sh
#!/bin/sh
powershell -NoProfile -ExecutionPolicy Bypass -File \
  "$(git rev-parse --show-toplevel)/scripts/hooks/pre-commit.ps1"
```

## Go API hook

For programmatic control (custom logic, extension filters, chaining checks),
use `ScanDir` or `FixDir` directly in a `//go:build ignore` Go file invoked
from the shell shim:

```sh
#!/bin/sh
# .git/hooks/pre-commit
exec go run "$(git rev-parse --show-toplevel)/scripts/hooks/pre-commit.go"
```

See [scripts/hooks/pre-commit.go](../scripts/hooks/pre-commit.go) for this
repository's working example and [docs/examples/driver/main.go](examples/driver/main.go)
for full API usage patterns.
