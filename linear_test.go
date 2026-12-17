// Regression tests for the v1.3.0 linear-time walks. Before v1.3.0 the
// per-position emoji check searched the rest of the input for a match, so
// Replace, ReplaceCount, ReplaceFile and the scanner's Replacements and
// CollectMatches paths took time quadratic in the input: ReplaceCount on
// 64 KiB of ASCII ending in one emoji took about 20 seconds, and 1 MiB (the
// DefaultMaxFileBytes limit) would take over an hour. Each case here runs
// on 1 MiB and must finish far inside the deadline.

package demojify_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	demojify "github.com/nicholashoule/demojify-sanitize"
)

// linearDeadline is generous for a linear pass over 1 MiB even under the
// race detector, and orders of magnitude short of the quadratic time.
const linearDeadline = 30 * time.Second

// withinDeadline runs fn on its own goroutine and fails the test if fn
// errs or has not returned by linearDeadline, instead of hanging until the
// test binary times out. fn reports through its error only, so a run that
// outlives the deadline never touches t.
func withinDeadline(t *testing.T, name string, fn func() error) {
	t.Helper()
	done := make(chan error, 1)
	start := time.Now()
	go func() { done <- fn() }()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		t.Logf("%s: %v", name, time.Since(start).Round(time.Millisecond))
	case <-time.After(linearDeadline):
		t.Fatalf("%s did not finish within %v: the walk is no longer linear", name, linearDeadline)
	}
}

func TestReplaceIsLinear(t *testing.T) {
	const size = 1 << 20
	repl := demojify.DefaultReplacements()
	asciiThenEmoji := strings.Repeat("a", size) + "\u2705"
	cjk := strings.Repeat("\u4E2D", size/3)
	cjkWithEmoji := strings.Repeat("\u4E2D\u6587"+strings.Repeat("\u5B57", 300)+"\U0001F680", size/(3*302+4))
	path := writeTempFile(t, t.TempDir(), "big.txt", asciiThenEmoji)

	withinDeadline(t, "ReplaceCount(ASCII + 1 emoji)", func() error {
		if _, n := demojify.ReplaceCount(asciiThenEmoji, repl); n != 1 {
			return fmt.Errorf("count = %d, want 1", n)
		}
		return nil
	})
	withinDeadline(t, "Replace(CJK)", func() error {
		if demojify.Replace(cjk, repl) != cjk {
			return errors.New("changed emoji-free CJK text")
		}
		return nil
	})
	withinDeadline(t, "Replace(CJK with emoji)", func() error {
		if strings.Contains(demojify.Replace(cjkWithEmoji, repl), "\U0001F680") {
			return errors.New("left an unmapped emoji")
		}
		return nil
	})
	withinDeadline(t, "ReplaceFile(ASCII + 1 emoji)", func() error {
		if n, err := demojify.ReplaceFile(path, repl); err != nil || n != 1 {
			return fmt.Errorf("= %d, %v; want 1, nil", n, err)
		}
		return nil
	})
}

func TestScanDirReplacementsIsLinear(t *testing.T) {
	// One 1 MiB line: the match builder walks it in one piece.
	const size = 1 << 20
	dir := t.TempDir()
	writeTempFile(t, dir, "line.txt", strings.Repeat("\u4E2D", size/3-2)+"\U0001F680")
	cfg := demojify.SafeScanConfig()
	cfg.Root = dir
	cfg.MaxFileBytes = 2 << 20
	cfg.Replacements = demojify.DefaultReplacements()
	cfg.CollectMatches = true
	withinDeadline(t, "ScanDir(Replacements, CollectMatches)", func() error {
		findings, err := demojify.ScanDir(cfg)
		if err != nil {
			return err
		}
		if len(findings) != 1 || len(findings[0].Matches) != 1 {
			return fmt.Errorf("got %d findings, want 1 with 1 match", len(findings))
		}
		return nil
	})
}

// TestSpacingIsLinear runs the spacing pass on one line of 1 MiB, or as many
// lines, that is nothing but emoji, spaces and quotes: it looks for the ends of
// the line and counts quotes, which must not start over at each emoji.
func TestSpacingIsLinear(t *testing.T) {
	for _, unit := range []string{"\"\u2705 ", "   \u2705   x", "\u2705\n"} {
		root := t.TempDir()
		writeTempFile(t, root, "big.txt", strings.Repeat(unit, 1<<20/len(unit)))
		for mode, repl := range map[string]map[string]string{"remove": nil, "replace": demojify.DefaultReplacements()} {
			cfg := demojify.SafeScanConfig()
			cfg.Root = root
			cfg.Replacements = repl
			withinDeadline(t, fmt.Sprintf("ScanDir(%s, %q)", mode, unit), func() error {
				findings, err := demojify.ScanDir(cfg)
				if err == nil && len(findings) != 1 {
					err = fmt.Errorf("%d findings, want 1", len(findings))
				}
				return err
			})
		}
	}
}
