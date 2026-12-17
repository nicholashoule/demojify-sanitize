// Package editorconfig finds the .editorconfig files that apply to a path,
// parses them, and matches their section globs (https://spec.editorconfig.org).
//
// It is for the demojify command only, which is why it is internal: the library
// never reads an .editorconfig. The command hands its Files to the scanner with
// NewContext, so that no exported function or option mentions them.
//
// Only the whitespace properties a rewrite can break are read:
// trim_trailing_whitespace, end_of_line and insert_final_newline.
//
// A scanned tree is untrusted input, and so are these files: a file is read
// only if it is a regular file of at most maxFileBytes, and globs are matched by
// tracking the set of reachable positions, so the time is proportional to glob
// length times path length, with no backtracking.
package editorconfig

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	fileName = ".editorconfig"
	// maxFileBytes is the size over which an .editorconfig is ignored.
	maxFileBytes = 256 << 10
	// maxGlobBytes is the length over which a section is ignored.
	maxGlobBytes = 1024
)

// Props are the properties that apply to a file, lowercased. An empty value
// means that no section sets the property, or that one unsets it.
type Props struct {
	TrimTrailingWhitespace, EndOfLine, InsertFinalNewline string
}

// config is one parsed .editorconfig.
type config struct {
	root     bool
	sections []section
}

type section struct {
	glob []globNode
	// props holds the recognized properties in file order.
	props []prop
}

type prop struct{ name, value string }

// Files finds and caches the .editorconfig files of one scan. It is not safe
// for concurrent use.
type Files struct {
	byDir map[string]*config
}

// New returns a Files that has read nothing yet.
func New() *Files {
	return &Files{byDir: make(map[string]*config)}
}

type contextKey struct{}

// NewContext returns a context that makes the scanner follow the .editorconfig
// files found through f.
func NewContext(ctx context.Context, f *Files) context.Context {
	return context.WithValue(ctx, contextKey{}, f)
}

// FromContext returns the Files in ctx, or nil when .editorconfig files are not
// to be read.
func FromContext(ctx context.Context) *Files {
	f, _ := ctx.Value(contextKey{}).(*Files)
	return f
}

// Props returns the properties for the file at path: those of the .editorconfig
// in its directory and each parent, up to one with root = true. A closer file
// wins over a farther one, and a later section over an earlier one.
func (f *Files) Props(path string) Props {
	var props Props
	abs, err := filepath.Abs(path)
	if err != nil {
		return props
	}
	type level struct {
		dir string
		cfg *config
	}
	var levels []level
	for dir := filepath.Dir(abs); ; {
		cfg := f.load(dir)
		if len(cfg.sections) > 0 {
			levels = append(levels, level{dir, cfg})
		}
		parent := filepath.Dir(dir)
		if cfg.root || parent == dir {
			break
		}
		dir = parent
	}
	for _, l := range slices.Backward(levels) {
		rel, err := filepath.Rel(l.dir, abs)
		if err != nil {
			continue
		}
		name := []rune("/" + filepath.ToSlash(rel))
		for _, s := range l.cfg.sections {
			if !globMatch(s.glob, name) {
				continue
			}
			for _, p := range s.props {
				props.set(p.name, p.value)
			}
		}
	}
	return props
}

func (p *Props) set(name, value string) {
	if value == "unset" {
		value = ""
	}
	switch name {
	case "trim_trailing_whitespace":
		p.TrimTrailingWhitespace = value
	case "end_of_line":
		p.EndOfLine = value
	case "insert_final_newline":
		p.InsertFinalNewline = value
	}
}

// load returns the parsed .editorconfig in dir, or an empty one when there is
// none that can be used. It is stat-ed first because opening a named pipe would
// block.
func (f *Files) load(dir string) *config {
	if cfg, ok := f.byDir[dir]; ok {
		return cfg
	}
	cfg := &config{}
	f.byDir[dir] = cfg
	path := filepath.Join(dir, fileName)
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return cfg
	}
	file, err := os.Open(path)
	if err != nil {
		return cfg
	}
	defer func() { _ = file.Close() }()
	if data, err := io.ReadAll(io.LimitReader(file, maxFileBytes+1)); err == nil && len(data) <= maxFileBytes {
		*cfg = parse(string(data))
	}
	return cfg
}

// parse parses the text of an .editorconfig. Lines it does not understand are
// ignored, as the specification asks.
func parse(text string) config {
	var cfg config
	inSection := false
	var cur *section // nil while in a section that is ignored
	for line := range strings.Lines(strings.TrimPrefix(text, "\ufeff")) {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		if line[0] == '[' {
			end := strings.LastIndexByte(line, ']')
			if end < 0 {
				continue
			}
			inSection, cur = true, nil
			if glob := line[1:end]; glob != "" && len(glob) <= maxGlobBytes {
				cfg.sections = append(cfg.sections, section{glob: parseSectionGlob(glob)})
				cur = &cfg.sections[len(cfg.sections)-1]
			}
			continue
		}
		at := strings.IndexAny(line, "=:")
		if at < 0 {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(line[:at]))
		value := line[at+1:]
		// Older files put a comment after the value.
		for _, mark := range []string{" #", " ;"} {
			value, _, _ = strings.Cut(value, mark)
		}
		value = strings.ToLower(strings.TrimSpace(value))
		switch name {
		case "root":
			if !inSection {
				cfg.root = value == "true"
			}
		case "trim_trailing_whitespace", "end_of_line", "insert_final_newline":
			if cur != nil {
				cur.props = append(cur.props, prop{name, value})
			}
		}
	}
	cfg.sections = slices.DeleteFunc(cfg.sections, func(s section) bool { return len(s.props) == 0 })
	return cfg
}

// globKind is what a globNode matches.
type globKind int

const (
	globRune      globKind = iota // the rune r
	globAnyRune                   // ?: one rune but not "/"
	globStar                      // *: any runes but "/"
	globDoubleAny                 // **: any runes
	globDirs                      // /**/: "/", or "/" any runes "/"
	globClass                     // [seq] or [!seq]: one rune in, or not in, ranges
	globAlt                       // {a,b}: any of alts
	globNumber                    // {n1..n2}: an integer from lo to hi
)

type globNode struct {
	kind   globKind
	r      rune
	negate bool
	ranges [][2]rune
	alts   [][]globNode
	lo, hi int
}

// parseSectionGlob parses a section name into a glob for a path that starts
// with "/" at the directory of the .editorconfig. A name without a slash
// applies to files in any directory below.
func parseSectionGlob(name string) []globNode {
	switch {
	case !strings.Contains(name, "/"):
		name = "/**/" + name
	case name[0] != '/':
		name = "/" + name
	}
	return parseGlob([]rune(name))
}

func parseGlob(s []rune) []globNode {
	var nodes []globNode
	literal := func(r rune) { nodes = append(nodes, globNode{kind: globRune, r: r}) }
	for i := 0; i < len(s); i++ {
		switch r := s[i]; r {
		case '\\':
			if i+1 < len(s) {
				i++
			}
			literal(s[i])
		case '/':
			if i+3 < len(s) && s[i+1] == '*' && s[i+2] == '*' && s[i+3] == '/' {
				nodes = append(nodes, globNode{kind: globDirs})
				i += 3
			} else {
				literal(r)
			}
		case '?':
			nodes = append(nodes, globNode{kind: globAnyRune})
		case '*':
			if i+1 < len(s) && s[i+1] == '*' {
				nodes = append(nodes, globNode{kind: globDoubleAny})
				i++
			} else {
				nodes = append(nodes, globNode{kind: globStar})
			}
		case '[':
			if node, n := parseClass(s[i:]); n > 0 {
				nodes = append(nodes, node)
				i += n - 1
			} else {
				literal(r)
			}
		case '{':
			alts, n := splitBraces(s[i:])
			switch {
			case n == 0:
				literal(r)
			case len(alts) == 1:
				if node, ok := parseNumberRange(string(alts[0])); ok {
					nodes = append(nodes, node)
				} else { // {name} is not an alternation but the text itself
					literal('{')
					nodes = append(nodes, parseGlob(alts[0])...)
					literal('}')
				}
				i += n - 1
			default:
				node := globNode{kind: globAlt}
				for _, alt := range alts {
					node.alts = append(node.alts, parseGlob(alt))
				}
				nodes = append(nodes, node)
				i += n - 1
			}
		default:
			literal(r)
		}
	}
	return nodes
}

// parseClass parses a bracket expression at the start of s and returns its
// length, or 0 when s has none: no closing bracket, nothing in it, or a slash
// in it.
func parseClass(s []rune) (node globNode, length int) {
	node.kind = globClass
	i := 1
	if i < len(s) && (s[i] == '!' || s[i] == '^') {
		node.negate = true
		i++
	}
	// next returns the rune at i, unescaped, and moves past it.
	next := func() rune {
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
		i++
		return s[i-1]
	}
	for i < len(s) {
		switch s[i] {
		case '/':
			return globNode{}, 0
		case ']':
			if len(node.ranges) == 0 {
				return globNode{}, 0
			}
			return node, i + 1
		}
		lo := next()
		hi := lo
		if i+1 < len(s) && s[i] == '-' && s[i+1] != ']' && s[i+1] != '/' {
			i++
			hi = next()
		}
		node.ranges = append(node.ranges, [2]rune{lo, hi})
	}
	return globNode{}, 0
}

// splitBraces splits the brace expression at the start of s at its own commas
// and returns its length, or 0 when the brace is never closed.
func splitBraces(s []rune) (alts [][]rune, length int) {
	depth, start := 0, 1
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '{':
			depth++
		case ',':
			if depth == 1 {
				alts = append(alts, s[start:i])
				start = i + 1
			}
		case '}':
			if depth--; depth == 0 {
				return append(alts, s[start:i]), i + 1
			}
		}
	}
	return nil, 0
}

func parseNumberRange(s string) (globNode, bool) {
	from, to, ok := strings.Cut(s, "..")
	if !ok {
		return globNode{}, false
	}
	lo, errLo := strconv.Atoi(from)
	hi, errHi := strconv.Atoi(to)
	if errLo != nil || errHi != nil {
		return globNode{}, false
	}
	return globNode{kind: globNumber, lo: lo, hi: hi}, true
}

// globMatch reports whether glob matches all of name.
func globMatch(glob []globNode, name []rune) bool {
	start := make([]bool, len(name)+1)
	start[0] = true
	end := globAdvance(glob, name, start)
	return len(end) > 0 && end[len(name)]
}

// globAdvance returns the positions in name that nodes can end at when they
// start at one of from, or nil when there is none.
func globAdvance(nodes []globNode, name []rune, from []bool) []bool {
	for i := range nodes {
		to := make([]bool, len(from))
		nodes[i].advance(name, from, to)
		if !slices.Contains(to, true) {
			return nil
		}
		from = to
	}
	return from
}

// advance sets in to every position the node can end at from one of from.
func (n *globNode) advance(name []rune, from, to []bool) {
	switch n.kind {
	case globAlt:
		for _, alt := range n.alts {
			for p, ok := range globAdvance(alt, name, from) {
				to[p] = to[p] || ok
			}
		}
	case globStar, globDoubleAny:
		in := false
		for p := range from {
			if p > 0 && name[p-1] == '/' && n.kind == globStar {
				in = false
			}
			in = in || from[p]
			to[p] = in
		}
	case globDirs:
		in := false // a "/" was matched at some position before p
		for p, r := range name {
			in = in || (from[p] && r == '/')
			to[p+1] = in && r == '/'
		}
	case globNumber:
		for p, ok := range from {
			if ok {
				n.advanceNumber(name, p, to)
			}
		}
	default:
		for p, r := range name {
			to[p+1] = from[p] && n.matchRune(r)
		}
	}
}

// advanceNumber marks the end of the integer that starts at p if it is in
// range. The integer is the whole run of digits; as in other EditorConfig
// implementations, one with a leading zero does not count.
func (n *globNode) advanceNumber(name []rune, p int, to []bool) {
	digits := p
	if p < len(name) && (name[p] == '+' || name[p] == '-') {
		digits++
	}
	end := digits
	for end < len(name) && name[end] >= '0' && name[end] <= '9' {
		end++
	}
	if end == digits || (name[digits] == '0' && end > digits+1) {
		return
	}
	if v, err := strconv.Atoi(string(name[p:end])); err == nil && v >= n.lo && v <= n.hi {
		to[end] = true
	}
}

func (n *globNode) matchRune(r rune) bool {
	switch n.kind {
	case globRune:
		return r == n.r
	case globAnyRune:
		return r != '/'
	default: // globClass
		in := slices.ContainsFunc(n.ranges, func(b [2]rune) bool { return r >= b[0] && r <= b[1] })
		return in != n.negate
	}
}
