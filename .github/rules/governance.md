---
applyTo: "**"
---

# Governance Instructions

## Line Limits

All files must stay within their configured line limit.
See [repogov-config.json](../repogov-config.json) for limits and rules.

- **Resolution order**: per-file override, first matching glob, default
- A limit of `0` exempts the file (status = SKIP)
- WARN at the configured `warning_threshold` percentage

## Staying Within a Limit

In priority order:

1. **Refactor first** -- remove redundancy, condense verbose explanations
2. **Move to `docs/`** -- relocate detailed content to the `docs/` directory
3. **Link, don't repeat** -- reference the canonical source instead of duplicating it
4. **Split only when necessary** -- only for a distinct concern; use cohesive files,
   descriptive names, and cross-references

## Enforcing Limits

```sh
go run github.com/nicholashoule/repogov/cmd/repogov@v0.10.0 -agent copilot       # check
go run github.com/nicholashoule/repogov/cmd/repogov@v0.10.0 -agent copilot init  # re-scaffold missing files
```

The pre-commit hook runs the same check on every commit: see
[scripts/hooks/pre-commit](../../scripts/hooks/pre-commit) (install with `make hooks`).
