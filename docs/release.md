# Releasing

A release is a tag on `main`, such as `v1.4.0`, with a section in
[CHANGELOG.md](../CHANGELOG.md). Go and pre-commit use the tag directly; pushing it
also publishes the GitHub release with that section as its notes.

## Preparing

In a pull request:

1. Rename `## [Unreleased]` in `CHANGELOG.md` to `## [X.Y.Z]`, without a date, and
   start a new empty `Unreleased` above it. Open the section with what the release
   is about and what a script that runs the CLI may notice.
2. Add the version to the links at the end of the file, and point `[Unreleased]`
   at it.
3. Change the version the examples name. `git grep -n '@vX.Y.Z'` with the previous
   one finds them in the documentation, the command help and the website; the
   pre-commit examples name it after `rev:`.

`go run ./tools/release vX.Y.Z` prints the notes.

## Tagging

Once the pull request is merged and CI has passed on `main`:

```sh
git switch main && git pull --ff-only
git tag v1.5.0 && git push origin v1.5.0
```

Do it soon after merging: the website deploys from `main`, and its examples work
only once the tag exists.

[release.yml](../.github/workflows/release.yml) then publishes the release. It
refuses a tag that is not on `main` or has no section in `CHANGELOG.md`, and marks
one such as `v1.5.0-rc.1` as a pre-release.

## When Something Goes Wrong

- **The workflow failed.** Run it again with `gh run rerun <run-id>`. It also
  corrects the title and notes of a release made by hand.
- **The release has a problem.** Release a new patch version. Never move or reuse a
  tag: the Go module proxy keeps the first copy of a version for good.
- **The website did not deploy.** The workflow tries twice. After that, start it
  again with `gh workflow run pages.yml`.
