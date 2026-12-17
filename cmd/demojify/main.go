// Command demojify audits a directory tree, or the files given, for emoji, reports
// every occurrence with file, line, and column, and optionally rewrites affected
// files.
//
// # CLI
//
// Install demojify:
//
//	go install github.com/nicholashoule/demojify-sanitize/cmd/demojify@v1.4.0
//
// Or run without installing:
//
//	go run github.com/nicholashoule/demojify-sanitize/cmd/demojify@v1.4.0 [flags] [path ...]
//
// # CLI Paths
//
// With one or more paths after the flags, demojify checks only those files and
// directories instead of -root, and reports each under the path as given. The
// same files are skipped as in a tree scan, so vendor/, a file inside it, or a
// file with a binary extension is not checked even when named; -root vendor
// does check it. With -root, paths are ignored, with a warning. This is how the
// pre-commit hook in .pre-commit-hooks.yaml checks only the files being
// committed.
//
// # CLI Subcommands
//
// demojify has no traditional subcommands. The operational mode is selected
// by flags:
//
//   - Audit (default): scan the directory tree and report all findings.
//   - Fix (-fix): rewrite affected files in place after reporting.
//   - Substitute (-sub): replace emoji with text tokens; implies -fix.
//   - Normalize (-normalize): collapse redundant whitespace; implies -fix.
//
// Modes may be combined; for example, -sub and -normalize apply both
// substitution and whitespace normalization in a single pass.
//
// # CLI Status Markers
//
// Human-readable output uses bracketed status tokens at the start of each line:
//
//   - [PASS]: no findings, or all findings fixed successfully.
//   - [WARN]: emoji detected in a file; reported with per-occurrence detail.
//   - [FAIL]: a write error occurred while applying a fix.
//
// These markers are suppressed when -quiet is set and replaced by structured
// JSON output when -json is set.
//
// # CLI Flags
//
//	-root <dir>      directory to scan (default: ".")
//	-fix             rewrite affected files in place after reporting
//	-sub             substitute emoji with text tokens instead of stripping;
//	                 implies -fix
//	-normalize       collapse redundant whitespace in all scanned files;
//	                 implies -fix; for prose, not code, since it changes
//	                 spaces inside strings too
//	-quiet           suppress all output except write errors; exit code only
//	                 (0 = clean, 1 = findings/errors)
//	-json            output findings as JSON to stdout (overrides -quiet)
//	-exts <.go,.md>  comma-separated extensions to scan (default: all files);
//	                 a leading dot is added automatically if omitted
//	-skip <dirs>     comma-separated directory names to skip in addition to the
//	                 defaults (.git, vendor, node_modules); a trailing slash is
//	                 added automatically if omitted
//	-version         print version and exit
//
// # CLI Exit Codes
//
//	0  no findings, or all findings fixed successfully
//	1  emoji found and -fix not set, a write error occurred, -root does not
//	   exist / is not a directory, or a path does not exist
//	2  an unknown flag was passed (flag package parse error)
//
// # CLI JSON Output
//
// With -json, all output is a single JSON object on stdout and the
// human-readable [PASS]/[WARN] text is suppressed. The envelope has one
// key, findings, an array of objects:
//
//   - path: forward-slash file path, relative to -root or under the path given.
//   - hasEmoji: whether the file contains emoji.
//   - matches: per-occurrence detail, omitted when empty; each element has
//     sequence (raw UTF-8 codepoints), replacement (mapped substitute or
//     empty), line (1-based), column (0-based byte offset), and context
//     (the full source line).
//   - fixed: present only with -fix or -sub; has success (bool),
//     count (int), and error (string, omitted on success).
//
// When no findings exist the output is {"findings":[]} with exit code 0.
// The JSON format is a stable, machine-readable API; downstream consumers
// should prefer it over parsing the text format.
//
// # CLI Default Scan Behavior
//
// The CLI uses [demojify.SafeScanConfig], so emoji removal is script-aware
// in every mode, -sub included: a Zero Width Joiner or variation selector
// that shapes script text is kept and not reported. It skips:
//
//   - Directories: .git/, vendor/, node_modules/ (plus any added via -skip).
//   - Suffixes: *_test.go.
//   - Binary, minified, compressed, and media extensions (e.g. .min.js,
//     .css.map, .gz, .bz2, .zip, .png, .woff2, .pdf, .wasm) -- skipped
//     before the file is opened, so minified assets never produce false
//     positives and the audit performs no I/O on files it cannot act on.
//
// All other file types are scanned unless -exts restricts them. Any
// remaining binary file is detected by a NUL byte in the first 512 bytes
// and skipped, and files larger than 1 MiB are skipped without being read
// past the limit.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"

	demojify "github.com/nicholashoule/demojify-sanitize"
	"github.com/nicholashoule/demojify-sanitize/internal/editorconfig"
)

// usageHeader is printed before the auto-generated flag list. It gives the
// synopsis and the flag-selected operational modes (demojify has no
// subcommands). flag.PrintDefaults appends the per-flag detail after this.
const usageHeader = `demojify -- audit a directory tree, or the files given, for emoji and optionally rewrite affected files.

Usage:
  demojify [flags]
  demojify [flags] path ...

demojify has no subcommands; the operational mode is selected by flags:
  audit (default)   scan and report all findings (exit 1 if any found)
  -fix              rewrite affected files in place after reporting
  -sub              substitute emoji with text tokens (implies -fix)
  -normalize        collapse redundant whitespace (implies -fix); for prose,
                    not code: it changes spaces inside strings too

A rewrite follows the project's .editorconfig (trim_trailing_whitespace, and
with -normalize end_of_line and insert_final_newline). Otherwise a file keeps
its line endings, and only the spaces beside an emoji change.

Flags:
`

// usageFooter is printed after the auto-generated flag list: exit codes and
// a few worked examples, mirroring docs/cli.md.
const usageFooter = `
Exit codes:
  0   no findings, or all findings fixed successfully
  1   emoji found without -fix, a write error, or invalid -root or path
  2   unknown flag (flag parse error)

Examples:
  demojify -root .                 audit the current tree (no writes)
  demojify -root . -fix            strip emoji in place
  demojify -root . -sub            substitute emoji with text tokens
  demojify -root . -exts .go,.md   restrict to Go and Markdown files
  demojify -root . -json           machine-readable JSON output
  demojify README.md docs          check one file and one directory

Full reference: https://github.com/nicholashoule/demojify-sanitize/blob/main/docs/cli.md
`

// usage writes the complete help text. It replaces the flag package default
// (which prints "Usage of <absolute-binary-path>:" with no description,
// synopsis, or examples) so `demojify -h` shows usable documentation.
func usage() {
	fmt.Fprint(os.Stderr, usageHeader)
	flag.PrintDefaults()
	fmt.Fprint(os.Stderr, usageFooter)
}

func main() {
	flag.Usage = usage

	root := flag.String("root", ".", "directory to scan")
	fix := flag.Bool("fix", false, "rewrite affected files in place")
	sub := flag.Bool("sub", false, "substitute emoji with text tokens (implies -fix)")
	normalize := flag.Bool("normalize", false, "collapse redundant whitespace in all scanned files, for prose, not code (implies -fix)")
	quiet := flag.Bool("quiet", false, "suppress all output except write errors; exit code only (0 = clean, 1 = findings/errors)")
	exts := flag.String("exts", "", "comma-separated extensions to scan, e.g. .go,.md (default: all)")
	skip := flag.String("skip", "", "comma-separated directory names to skip in addition to defaults, e.g. dist,build")
	jsonOut := flag.Bool("json", false, "output findings as JSON (overrides -quiet)")
	version := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *version {
		fmt.Println(cliVersion())
		return
	}

	if *sub || *normalize {
		*fix = true
	}

	rootGiven := false
	flag.Visit(func(f *flag.Flag) { rootGiven = rootGiven || f.Name == "root" })
	paths, ignored := pathArgs(flag.Args(), rootGiven)
	if len(ignored) > 0 && !*quiet {
		why := "flags go before paths"
		if rootGiven {
			why = "-root is given"
		}
		fmt.Fprintf(os.Stderr, "demojify: ignoring %q: %s\n", ignored, why)
	}
	if len(paths) == 0 {
		// Validate root exists and is a directory.
		rootInfo, rootErr := os.Stat(*root)
		if rootErr != nil {
			log.Fatalf("root directory: %v", rootErr)
		}
		if !rootInfo.IsDir() {
			log.Fatalf("root is not a directory: %s", *root)
		}
	}

	// SafeScanConfig, the recommended preset: emoji removal is ScriptAware,
	// so a Zero Width Joiner that shapes script text (a Devanagari
	// half-form, for one) is kept rather than stripped by -fix or -sub
	// (ScanConfig.Replacements honors ScriptAware).
	cfg := demojify.SafeScanConfig()
	cfg.Root = *root
	cfg.CollectMatches = true
	if *normalize {
		cfg.Options.NormalizeWhitespace = true
	}

	if *skip != "" {
		for d := range strings.SplitSeq(*skip, ",") {
			d = strings.TrimSpace(d)
			if d == "" {
				continue
			}
			// Auto-append trailing slash if missing, matching SkipDirs convention.
			if !strings.HasSuffix(d, "/") {
				d += "/"
			}
			cfg.SkipDirs = append(cfg.SkipDirs, d)
		}
	}

	if *exts != "" {
		for e := range strings.SplitSeq(*exts, ",") {
			e = strings.TrimSpace(e)
			if e == "" {
				continue
			}
			// Auto-prepend dot if missing, so "-exts go,md" works like "-exts .go,.md".
			if !strings.HasPrefix(e, ".") {
				e = "." + e
			}
			cfg.Extensions = append(cfg.Extensions, e)
		}
	}

	if *sub {
		cfg.Replacements = demojify.DefaultReplacements()
	}

	// A rewrite follows the project's .editorconfig. Only this command reads
	// one: the library has no option for it.
	ctx := editorconfig.NewContext(context.Background(), editorconfig.New())
	var findings []fileFinding
	var err error
	if len(paths) > 0 {
		findings, err = scanPaths(ctx, &cfg, paths)
	} else {
		findings, err = scanRoot(ctx, &cfg)
	}
	if err != nil {
		log.Fatalf("scan error: %v", err)
	}

	if len(findings) == 0 {
		if *jsonOut {
			writeJSON(jsonResult{Findings: []jsonFinding{}})
		} else if !*quiet {
			fmt.Println("[PASS] no findings")
		}
		return
	}

	exitCode := 0
	var jFindings []jsonFinding

	for _, f := range findings {
		var jf jsonFinding
		if *jsonOut {
			jf = jsonFinding{
				Path:     f.Path,
				HasEmoji: f.HasEmoji,
			}
			for _, m := range f.Matches {
				jf.Matches = append(jf.Matches, jsonMatch{
					Sequence:    m.Sequence,
					Replacement: m.Replacement,
					Line:        m.Line,
					Column:      m.Column,
					Context:     m.Context,
				})
			}
		} else if !*quiet {
			fmt.Printf("\n[WARN] %s\n", f.Path)
			if len(f.Matches) == 0 && !f.HasEmoji {
				// File changed due to whitespace normalization only.
				fmt.Println("  (whitespace normalized, no emoji found)")
			}
			for _, m := range f.Matches {
				display := m.Replacement
				if display == "" {
					display = "(stripped)"
				}
				fmt.Printf("  line %d col %d: %q -> %q\n", m.Line, m.Column, m.Sequence, display)
			}
		}

		if *fix {
			// Always write the fully-cleaned content from the Finding.
			// f.Cleaned has emoji stripped/substituted with inline spaces
			// already collapsed; len(f.Matches) equals the total number of
			// emoji occurrences (substitutions plus removals).
			changed, werr := f.write()
			var n int
			if changed {
				n = len(f.Matches)
			}
			if werr != nil {
				if *jsonOut {
					jf.Fixed = &jsonFix{Error: werr.Error()}
				} else {
					fmt.Fprintf(os.Stderr, "  [FAIL] write %s: %v\n", f.Path, werr)
				}
				exitCode = 1
			} else {
				if *jsonOut {
					jf.Fixed = &jsonFix{Success: true, Count: n}
				} else if !*quiet {
					switch {
					case !changed:
						fmt.Printf("  [PASS] already fixed through another path\n")
					case n == 0 && !f.HasEmoji:
						fmt.Printf("  [PASS] fixed 1 file (whitespace only)\n")
					default:
						fmt.Printf("  [PASS] fixed %d occurrence(s)\n", n)
					}
				}
			}
		} else {
			exitCode = 1
		}

		if *jsonOut {
			jFindings = append(jFindings, jf)
		}
	}

	if *jsonOut {
		writeJSON(jsonResult{Findings: jFindings})
	}

	os.Exit(exitCode)
}

// pathArgs splits the arguments after the flags into the paths to check and
// those to ignore. Through v1.3.0 the CLI ignored them all, so what cannot be
// meant as a path still is, rather than failing a command that used to work:
// everything when -root is given, and whatever follows a misplaced flag. As in
// the go command, dir/... means dir.
func pathArgs(args []string, rootGiven bool) (paths, ignored []string) {
	if rootGiven {
		return nil, args
	}
	for i, arg := range args {
		if i > 0 && strings.HasPrefix(arg, "-") {
			if _, err := os.Lstat(arg); err != nil {
				return paths, args[i:]
			}
		}
		if dir, ok := strings.CutSuffix(filepath.ToSlash(arg), "/..."); ok {
			arg = filepath.FromSlash(dir + "/")
		}
		paths = append(paths, arg)
	}
	return paths, nil
}

// fileFinding is a finding with what -fix needs to write it.
type fileFinding struct {
	demojify.Finding
	// file is the filesystem path of the file or of a link to it.
	file string
	// dir is the directory a link's target must be in for -fix to write it.
	dir string
}

// write writes the cleaned content. A link stays a link: its target is written,
// provided it is inside dir, so that a link in a tree cannot direct a write
// elsewhere. It returns false and no error when the file already holds the
// cleaned content, having been written through another path.
func (f *fileFinding) write() (changed bool, err error) {
	file := f.file
	info, err := os.Lstat(file)
	if err != nil {
		return false, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		if file, err = linkTarget(file, f.dir); err != nil {
			return false, err
		}
	}
	changed, err = demojify.WriteFinding(file, f.Finding)
	if errors.Is(err, demojify.ErrFileChanged) {
		if now, readErr := os.ReadFile(file); readErr == nil && string(now) == f.Cleaned {
			return false, nil
		}
	}
	return changed, err
}

// linkTarget returns the resolved path of the file link leads to, or an error
// when it is not inside dir.
func linkTarget(link, dir string) (string, error) {
	target, err := realPath(link)
	if err != nil {
		return "", err
	}
	base, err := realPath(dir)
	if err != nil {
		return "", err
	}
	if rel, err := filepath.Rel(base, target); err != nil || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("link to %s, outside %s; name that file to fix it", target, base)
	}
	return target, nil
}

// realPath returns path as an absolute path without links. It is made absolute
// first, since the working directory may itself be reached through a link.
func realPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

// scanRoot scans the tree at cfg.Root.
func scanRoot(ctx context.Context, cfg *demojify.ScanConfig) ([]fileFinding, error) {
	found, err := demojify.ScanDirContext(ctx, *cfg)
	if err != nil {
		return nil, err
	}
	findings := make([]fileFinding, 0, len(found))
	for _, f := range found {
		file := filepath.Join(cfg.Root, filepath.FromSlash(f.Path))
		findings = append(findings, fileFinding{Finding: f, file: file, dir: cfg.Root})
	}
	return findings, nil
}

// scanPaths scans each of paths, a file or a directory, with cfg's filters and
// returns the findings under the path as given. A file reached twice, by a
// relative and an absolute path for one, is reported once.
func scanPaths(ctx context.Context, cfg *demojify.ScanConfig, paths []string) ([]fileFinding, error) {
	var findings []fileFinding
	seen := make(map[string]bool)
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if isSkipped(p, info.IsDir(), cfg.SkipDirs) {
			continue
		}
		// ScanDir walks from cfg.Root, and a walk from a file visits just
		// that file, as ".", so both kinds go through the same filters.
		one := *cfg
		one.Root = p
		found, err := demojify.ScanDirContext(ctx, one)
		if err != nil {
			return nil, err
		}
		for _, f := range found {
			full, dir := filepath.Clean(p), "."
			if info.IsDir() {
				full, dir = filepath.Join(p, filepath.FromSlash(f.Path)), p
			}
			abs, err := filepath.Abs(full)
			if err != nil {
				return nil, err
			}
			if seen[abs] {
				continue
			}
			seen[abs] = true
			f.Path = filepath.ToSlash(full)
			findings = append(findings, fileFinding{Finding: f, file: full, dir: dir})
		}
	}
	return findings, nil
}

// isSkipped reports whether skipDirs names a directory on the way from the
// working directory to path, or path itself when isDir. Directories that hold
// the working directory do not count, so a checkout inside some vendor/ is
// still scanned.
func isSkipped(path string, isDir bool, skipDirs []string) bool {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	wd, err := os.Getwd()
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(wd, abs)
	if err != nil {
		rel = abs // another Windows volume: no directory is shared
	}
	if !isDir {
		rel = filepath.Dir(rel)
	}
	for dir := range strings.SplitSeq(filepath.ToSlash(rel), "/") {
		if slices.Contains(skipDirs, dir+"/") || slices.Contains(skipDirs, dir) {
			return true
		}
	}
	return false
}

// cliVersion returns the module version reported by the Go build system.
// A semver tag (e.g. "v1.0.0") is embedded only when the binary is installed
// from a published tagged release (e.g. "go install ...@v1.4.0"). Builds from
// local source -- whether via "go run", "go build", or "go install" without a
// version suffix -- have the version set to "(devel)" by the Go toolchain.
// The empty-string fallback is a defensive guard for unusual non-module build
// contexts where debug.ReadBuildInfo() succeeds but Main.Version is unset.
func cliVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "demojify version unknown"
	}
	v := info.Main.Version
	if v == "" {
		v = "(devel)"
	}
	return "demojify " + v
}

// jsonResult is the top-level JSON envelope written when -json is set.
type jsonResult struct {
	Findings []jsonFinding `json:"findings"`
}

// jsonFinding describes a single file with findings in JSON output.
type jsonFinding struct {
	Path     string      `json:"path"`
	HasEmoji bool        `json:"hasEmoji"`
	Matches  []jsonMatch `json:"matches,omitempty"`
	Fixed    *jsonFix    `json:"fixed,omitempty"`
}

// jsonMatch describes a single matched codepoint sequence in JSON output.
type jsonMatch struct {
	Sequence    string `json:"sequence"`
	Replacement string `json:"replacement"`
	Line        int    `json:"line"`
	Column      int    `json:"column"`
	Context     string `json:"context"`
}

// jsonFix describes the result of a fix operation on a single file.
type jsonFix struct {
	Success bool   `json:"success"`
	Count   int    `json:"count"`
	Error   string `json:"error,omitempty"`
}

// writeJSON encodes v as indented JSON to stdout. If the write fails (e.g.
// broken pipe), a diagnostic is printed to stderr and the process exits with
// code 1.
func writeJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		fmt.Fprintln(os.Stderr, "error writing JSON output:", err)
		os.Exit(1)
	}
}
