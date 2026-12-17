# Git Hooks Integration

Integrate `demojify-sanitize` into a Git pre-commit hook to catch emoji before
code is committed, with the [pre-commit](#pre-commit-framework) framework or
with a plain Git hook, which needs no framework.

## pre-commit framework

For [pre-commit](https://pre-commit.com), add to `.pre-commit-config.yaml`
(from v1.4.0):

```yaml
repos:
  - repo: https://github.com/nicholashoule/demojify-sanitize
    rev: v1.4.0
    hooks:
      - id: demojify
```

It checks the text files being committed, and reports emoji without changing
anything. pre-commit builds the CLI from the tag, downloading Go when it is not
installed (pre-commit 3.0 or later), and `pre-commit autoupdate` raises `rev`.
`*_test.go` files and the CLI's other
[default exclusions](cli.md#default-scan-behavior) are not checked.

### Choosing the files

Use pre-commit's own filters, two regular expressions on the path:

```yaml
      - id: demojify
        files: \.(go|md|ya?ml|json)$     # only these; leave out for all text files
        exclude: ^(build|testdata)/
```

A project that already runs the CLI can pass the same [flags](cli.md#flags)
instead. Quote the lists: YAML splits an unquoted one at its commas, and the
hook then fails on a path such as `.md`.

```yaml
      - id: demojify
        args: [-skip, "build,testdata", -exts, ".go,.md,.yml,.yaml,.json"]
```

### Rewriting

First see, without `-sub` or `-fix`, what it finds in every file of the project:

```sh
pre-commit run demojify --all-files
```

Exclude what has to stay. A symbol can be part of a page, such as a cross
(U+2715) that a style sheet shows as a close button, and a test file may need
its emoji. In CSS, an escape does not need an exception: `content: "\2715"` shows
the same cross and is not reported. Then add `-sub`, or `-fix`:

```yaml
      - id: demojify
        args: [-sub]                     # replace emoji with text; -fix removes them
        exclude: ^testdata/|\.css$
```

A rewrite follows the project's [`.editorconfig`](cli.md#editorconfig), and
changes only the spaces [beside an emoji](spacing.md). pre-commit fails the
commit that was rewritten; review the change, stage it, and commit again.

## Getting the CLI

The hooks below run a `demojify` binary from `.git/hooks/`. Build it from this
repository so the hook never fetches remote code:

```sh
go build -o .git/hooks/demojify ./cmd/demojify
```

To use a published release instead, either install it and copy the binary
into `.git/hooks/` ([cli.md](cli.md#installation)), or replace
`"$root/.git/hooks/demojify"` in the hooks with
`go run github.com/nicholashoule/demojify-sanitize/cmd/demojify@v1.4.0`. Pin the
tag so every developer runs the same release.

## The plain Git hook

Audits the working tree, and blocks the commit when there are emoji. It changes
nothing:

```sh
#!/bin/sh
# .git/hooks/pre-commit
root="$(git rev-parse --show-toplevel)"
"$root/.git/hooks/demojify" -root "$root" -exts .go,.md
```

This one also substitutes them in the working tree, so the rewrite can be
reviewed. See [Rewriting](#rewriting) for what to leave out first, here with
`-skip` and `-exts`:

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

go run github.com/nicholashoule/demojify-sanitize/cmd/demojify@v1.4.0 -root $root -exts .go,.md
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
