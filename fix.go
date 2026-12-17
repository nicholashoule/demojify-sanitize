// FixDir: scan a tree with scanDirCounted and write back every changed file,
// rejecting any target that resolves outside the root (isInsideDir) after
// symlink evaluation. Per-file failures are joined with errors.Join.

package demojify

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// FixDir walks the directory tree at root, applies the sanitization or
// replacement pipeline described by cfg, and writes back every file whose
// content changed. It returns the number of files fixed (written back), the
// number of qualifying text files that were already clean (needed no
// changes), and any error from the underlying scan.
//
// The clean count includes every text file that passed all filters
// (extensions, exempt files/suffixes, size limit, binary detection) and
// whose sanitized content was identical to its original content.
//
// FixDir sets cfg.Root to root before scanning, so callers do not need to
// set it separately. All other [ScanConfig] fields -- SkipDirs, Extensions,
// ExemptFiles, ExemptSuffixes, SkipExtensions, MaxFileBytes, Options,
// Replacements, and CollectMatches -- behave identically to [ScanDir].
//
// Each resolved write target is validated to remain within root, preventing
// path-traversal writes via ".." components or symlinks in [Finding.Path].
// Both the root and each target are resolved through [filepath.EvalSymlinks]
// before comparison, so a symlink inside root that points outside it is
// also rejected.
//
// A symbolic link to a file inside root stays a link: its target is rewritten,
// once, however many links lead to it.
//
// Original file permissions are preserved (see [WriteFinding]).
//
// FixDir returns an error when the directory scan fails (e.g., the root
// directory does not exist), when root cannot be resolved to an absolute
// path, or when one or more files are skipped due to path-resolution or
// write errors. In the partial-failure case each skipped file produces a
// separate error (joined via [errors.Join]) that includes the file path and
// the underlying cause; callers can inspect individual errors with
// [errors.As] or [errors.Is]. A file another writer changed after the scan
// read it is skipped, not overwritten, and its error wraps [ErrFileChanged];
// as in [WriteFinding], the check is best-effort (see [ErrFileChanged]). The
// fixed and clean counts are still valid; callers that need finer control
// should use [ScanDir] plus [WriteFinding] directly.
func FixDir(root string, cfg ScanConfig) (fixed, clean int, err error) { //nolint:gocritic // hugeParam: ScanConfig is passed by value per public API contract
	cfg.Root = root

	findings, scanned, scanErr := scanDirCounted(context.Background(), cfg)
	if scanErr != nil {
		return 0, 0, scanErr
	}

	if root == "" {
		root = "."
	}

	absRoot, absErr := filepath.Abs(root)
	if absErr != nil {
		return 0, 0, fmt.Errorf("resolve root: %w", absErr)
	}
	// Resolve symlinks on root so that symlink targets inside root that
	// point outside it are caught by isInsideDir.
	realRoot, evalErr := filepath.EvalSymlinks(absRoot)
	if evalErr != nil {
		return 0, 0, fmt.Errorf("resolve root symlinks: %w", evalErr)
	}

	var errs []error
	for _, f := range findings {
		absPath := filepath.Join(root, filepath.FromSlash(f.Path))

		// Resolve to absolute, evaluate symlinks, and verify the real
		// target stays within the real root. This prevents path-traversal
		// via ".." components and via symlinks that point outside root.
		resolved, resolveErr := filepath.Abs(absPath)
		if resolveErr != nil {
			errs = append(errs, fmt.Errorf("fixdir: resolve %s: %w", f.Path, resolveErr))
			continue
		}
		realPath, evalErr := filepath.EvalSymlinks(resolved)
		if evalErr != nil {
			errs = append(errs, fmt.Errorf("fixdir: eval symlinks %s: %w", f.Path, evalErr))
			continue
		}
		if !isInsideDir(realPath, realRoot) {
			errs = append(errs, fmt.Errorf("fixdir: %s resolves outside root", f.Path))
			continue
		}

		changed, werr := WriteFinding(realPath, f)
		if errors.Is(werr, ErrFileChanged) {
			// A file and a link to it are two findings for one file: once the
			// first is written, the file already holds what the second wants.
			if done, err := unchanged(realPath, f.Cleaned); err == nil && done {
				continue
			}
		}
		if werr != nil {
			errs = append(errs, fmt.Errorf("fixdir: write %s: %w", f.Path, werr))
			continue
		}
		if changed {
			fixed++
		}
	}

	clean = scanned - len(findings)
	if len(errs) > 0 {
		return fixed, clean, errors.Join(errs...)
	}
	return fixed, clean, nil
}

// isInsideDir reports whether target is equal to or a child of dir.
// Both paths must be absolute and cleaned (as returned by filepath.Abs).
func isInsideDir(target, dir string) bool {
	rel, err := filepath.Rel(dir, target)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}
