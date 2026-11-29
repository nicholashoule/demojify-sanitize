# Copilot Instructions

This file provides repository-level context to GitHub Copilot and compatible AI coding agents.

## Scoped Instructions

See modular instruction files in `.github/rules/` for scoped rules.
Use the `*.md` naming convention and set `applyTo` in the YAML frontmatter (e.g. `applyTo: "**/*.go"`) to scope each file.

Long-form project context lives in [README.md](../README.md) and [docs/](../docs/).

## File Constraints

Line limits, how to stay within them, and the `repogov` commands that check them:
[rules/governance.md](rules/governance.md).

## File Naming Conventions

**Prefer lowercase filenames** in `docs/` and `.github/` directories:

- Use `kebab-case` or `snake_case` for multi-word filenames
- Exception: `*_AUDIT.md` files in `docs/` may use uppercase
- Exception: GitHub-mandated filenames remain uppercase (e.g., `CODEOWNERS`)

## Repository Conventions

- Follow existing code style and patterns
- Keep files within their line limits ([rules/governance.md](rules/governance.md))
- Write tests for new functionality
