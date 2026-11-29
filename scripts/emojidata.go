//go:build ignore

// emojidata.go refreshes testdata/emoji-data.txt, the Unicode Emoji data
// file TestUnicodeEmojiData checks the emoji ranges against. It downloads
// emoji-data.txt for the given Unicode version (or reads -in), keeps the
// license and version header, and drops every trailing comment: those
// comments hold the emoji themselves, which the repository's own emoji
// audit and pre-commit hook would flag. The data lines are unchanged.
//
// Usage:
//
//	go run scripts/emojidata.go 18.0.0
//	go run scripts/emojidata.go -in emoji-data.txt
//
// Then run `go test -run TestUnicodeEmojiData .` and follow
// docs/unicode-coverage.md, "Updating to a new Unicode version".
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const out = "testdata/emoji-data.txt"

func main() {
	in := flag.String("in", "", "read this local emoji-data.txt instead of downloading")
	flag.Parse()
	var data []byte
	var err error
	switch {
	case *in != "":
		data, err = os.ReadFile(*in)
	case flag.NArg() == 1:
		data, err = fetch(flag.Arg(0))
	default:
		fmt.Fprintln(os.Stderr, "usage: go run scripts/emojidata.go <version, e.g. 17.0.0> | -in <file>")
		os.Exit(2)
	}
	if err != nil {
		fail(err)
	}
	stripped, err := strip(data)
	if err != nil {
		fail(err)
	}
	if err := os.WriteFile(out, stripped, 0o644); err != nil {
		fail(err)
	}
	fmt.Fprintf(os.Stderr, "[PASS] wrote %s (%d bytes)\n", out, len(stripped))
}

func fetch(version string) ([]byte, error) {
	url := "https://www.unicode.org/Public/" + version + "/ucd/emoji/emoji-data.txt"
	client := &http.Client{Timeout: time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

// strip keeps the header comment block and every data line without its
// trailing comment, and refuses output holding anything but ASCII and the
// copyright and registered signs of the license notice.
func strip(data []byte) ([]byte, error) {
	var b bytes.Buffer
	header := true
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), " \t\r")
		if strings.HasPrefix(line, "#") {
			if header {
				b.WriteString(line + "\n")
			}
			continue
		}
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = strings.TrimRight(line[:i], " \t")
		}
		if line == "" {
			continue
		}
		header = false
		b.WriteString(line + "\n")
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if header {
		return nil, fmt.Errorf("no data lines: not an emoji-data.txt file")
	}
	for i, r := range b.String() {
		if r > 0x7E && r != '\u00A9' && r != '\u00AE' {
			return nil, fmt.Errorf("unexpected U+%04X at byte %d", r, i)
		}
	}
	return b.Bytes(), nil
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "[FAIL] %v\n", err)
	os.Exit(1)
}
