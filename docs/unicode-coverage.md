# Unicode Coverage

This document describes which Unicode codepoints `Demojify` (and by extension
`Sanitize`) removes, which are intentionally excluded, and why.

## What is removed

`Demojify` removes every codepoint matched by the internal `emojiRE` regex.
The regex is a character class covering the Unicode emoji/pictographic
assignments through Unicode 17.0 (`UnicodeVersion`; see
[Unicode versions and updates](#unicode-versions-and-updates)).

| Range | Description |
|-------|-------------|
| U+2139 | Information Source |
| U+231A–U+231B | Watch, Hourglass Done |
| U+23CF | Eject Symbol |
| U+23E9–U+23F3 | Fast-forward through Hourglass (media controls) |
| U+23F8–U+23FA | Pause, Stop, Record buttons |
| U+24C2 | Circled M |
| U+25AA–U+25AB | Black/White Small Square |
| U+25B6 | Black Right-Pointing Triangle (play button) |
| U+25C0 | Black Left-Pointing Triangle (reverse button) |
| U+25FB–U+25FE | Medium squares |
| U+2600–U+27BF | Miscellaneous Symbols and Dingbats (sun, moon, stars, arrows, checkmarks, ...) |
| U+2934–U+2935 | Curved arrows |
| U+2B05–U+2B07 | Directional arrows (left, up, down) |
| U+2B1B–U+2B1C | Large Black/White Square |
| U+2B50 | White Medium Star |
| U+2B55 | Heavy Large Circle |
| U+3030 | Wavy Dash |
| U+303D | Part Alternation Mark |
| U+3297 | Circled Ideograph Congratulation |
| U+3299 | Circled Ideograph Secret |
| U+1F000–U+1FAFF | All supplementary emoji blocks: Mahjong tiles, dominoes, playing cards, enclosed alphanumerics, transport/map symbols, miscellaneous symbols, emoticons, skin-tone modifiers, geometric shapes, supplemental arrows, supplemental symbols and pictographs, chess symbols, symbols and pictographs extended-A (includes all Emoji 17.0 additions) |
| U+200D | Zero Width Joiner (used in multi-part emoji sequences; stripped individually) |
| U+20E3 | Combining Enclosing Keycap |
| U+E0020–U+E007F | Tags block (tag characters used in subdivision flag sequences: England, Scotland, Wales) |
| U+FE00–U+FE0F | Variation Selectors 1–16 (the FE0F emoji presentation selector) |

U+2600–U+27BF and U+1F000–U+1FAFF are matched whole. That is what removes
emoji Unicode adds later without a new release, and it also removes about
1,460 codepoints in those blocks that Unicode does not mark as emoji: Mahjong
and domino tiles, playing cards, enclosed alphanumerics such as circled and
parenthesized letters, alchemical symbols, extended geometric shapes,
supplemental arrows, chess symbols, and dingbats such as U+2713 (check mark).
`TechnicalSymbolRanges` keeps the technical ones most often wanted.

### How multi-codepoint sequences are handled

The regex matches and removes individual codepoints. It does not understand
multi-codepoint sequences as atomic units. This means:

- A ZWJ sequence like [woman] + U+200D + [laptop] is stripped codepoint by
  codepoint: the woman emoji, the ZWJ, and the laptop emoji are each removed.
- A subdivision flag like [U+1F3F4 U+E0067 U+E0062 U+E0065 U+E006E U+E0067
  U+E007F] (England) is also stripped completely because both U+1F3F4
  (Waving Black Flag) and the U+E0020–U+E007F tag range are covered.
- Skin-tone modifier codepoints (U+1F3FB–U+1F3FF) fall within U+1F000–U+1FAFF
  and are stripped, with their base or alone. Hair components
  (U+1F9B0–U+1F9B3) go with the rest of their ZWJ sequence.
- A flag is a pair of regional indicators (U+1F1E6–U+1F1FF); both are in
  U+1F000–U+1FAFF, so the flag is removed whole, and so is a lone indicator.
- A keycap (a digit, `#` or `*`, then U+FE0F and U+20E3) keeps its base: the
  selector and U+20E3 are removed, so the keycap for one becomes `1`.

`TestUnicodeEmojiSequences` in [unicode_data_test.go](../unicode_data_test.go)
pins each of these cases, with and without `ScriptAware`.

The only artifact this can leave is whitespace between the words that
surrounded the emoji. Use `Normalize` (or `-normalize` in the CLI) to clean
those up.

### Script-aware removal (`Options.ScriptAware`, v1.1.0)

Two of the matched codepoints also belong to ordinary written language:

- **U+200D Zero Width Joiner.** Devanagari, Malayalam, Sinhala and other
  Indic scripts use it to choose a half form, a chillu or a conjunct
  (ka + virama + ZWJ + ssa is a different rendering from ka + virama + ssa).
- **U+FE00-U+FE0D standardized variation selectors.** CJK compatibility
  ideographs, Mongolian and mathematical symbols use them to pick a glyph.

By default both are removed wherever they appear, and `ContainsEmoji`
reports them, so Indic text with a joiner reads as containing emoji. With
`Options.ScriptAware` (and `ContainsEmojiWith`), which `SafeOptions`,
`SanitizeSafe` and `SafeScanConfig` turn on (v1.2.0):

| Codepoint | Removed when | Kept when |
|---|---|---|
| U+200D ZWJ | an emoji is on either side (skipping variation selectors, so `heart + U+FE0F + ZWJ + fire` loses all of it) | it joins anything else |
| U+FE00-U+FE0D | it follows an emoji | it follows anything else |
| U+FE0E, U+FE0F presentation selectors | always, as by default | never: they only choose text or emoji presentation, and removing them leaves the base in its text form (the digit of a keycap, the plain copyright sign) |
| every other matched codepoint | always, as by default | never |

ScriptAware never removes anything the default keeps: its output differs from
the default's only by joiners and variation selectors it kept, and a test
checks that over 20,000 random strings. It is opt-in, so the default behavior
of every function is unchanged. It applies to `Sanitize` and the functions
built on it, to the scanner through `ScanConfig.Options` (with
`ScanConfig.Replacements` set too, since v1.2.0), and to `ContainsEmojiWith`;
`Demojify`, `ContainsEmoji`, `CountEmoji` and the `Replace` family, which
take no `Options`, keep the default rules.

## What is intentionally NOT removed

The following codepoints are explicitly out of scope.

### Legal and trademark symbols

| Codepoint | Symbol | Reason |
|-----------|--------|--------|
| U+00A9 | (c) | Copyright notice -- legally significant in documents, licenses, and source code headers |
| U+00AE | (R) | Registered trademark -- legally significant |
| U+2122 | TM | Trademark symbol -- legally significant |

Removing these from a legal notice, license file, or product documentation
would corrupt the document's meaning. They need no allow list. Written with
the emoji presentation selector, the selector is removed and the plain sign
stays: U+00A9 U+FE0F becomes U+00A9.

### Mathematical and technical arrows

| Range | Description | Reason |
|-------|-------------|--------|
| U+2190–U+2193 | Basic directional arrows (left, up, right, down) | Widely used in mathematical notation, type theory, data-flow diagrams, and technical documentation |
| U+21D0–U+21D3 | Double arrows | Logical implication in math and type systems |

These are not emoji. They appear in Unicode's "Arrows" block (U+2190–U+21FF),
which predates emoji and is used extensively in academic and technical writing.

Note that `DefaultReplacements()` maps U+2192 (`->`) and related arrows so
they can be substituted in documentation pipelines via `Replace`/`-sub`. This
is opt-in: `Demojify` alone does not touch them.

### Emoji that default to text, outside the matched blocks

Unicode marks a few symbols in the punctuation, arrow and technical blocks as
emoji, though they display as text unless followed by U+FE0F. They are kept;
a following U+FE0F is removed, so each is left in its text form.

| Codepoint | Symbol |
|-----------|--------|
| U+203C | Double exclamation mark |
| U+2049 | Exclamation question mark |
| U+2194–U+2199 | Left-right, up-down and diagonal arrows |
| U+21A9–U+21AA | Arrows with hook |
| U+2328 | Keyboard |
| U+0023, U+002A, U+0030–U+0039 | `#`, `*` and the digits: keycap bases |

Which of them `DefaultReplacements()` substitutes:
[compliance/EMOJI_AUDIT.md](compliance/EMOJI_AUDIT.md#known-gaps).

U+1FC00–U+1FFFD, unassigned codepoints Unicode reserves for future
pictographs, are not matched either. Together with the legal signs above,
this is the complete list of emoji `Demojify` keeps in Unicode 17.0:
`TestUnicodeEmojiData` fails if one is removed or another is kept.

To keep the emoji form of a keycap rather than its base character, list the
sequences in `AllowedEmojis`. `AllowedRanges` cannot do it: it keeps a
codepoint everywhere, so allowing U+FE0F or U+20E3 would keep them after
every emoji.

```go
opts := demojify.SafeOptions()
for _, base := range "0123456789#*" {
	opts.AllowedEmojis = append(opts.AllowedEmojis, string([]rune{base, 0xFE0F, 0x20E3}))
}
```

### All non-emoji Unicode scripts and blocks

CJK (Chinese, Japanese, Korean), Arabic, Hebrew, Cyrillic, Latin Extended,
Greek, Devanagari, and all other writing-system codepoints are untouched.
The library targets decorative pictographic content, not written language.
The exception is the joiner and the variation selectors those scripts share
with emoji sequences: removed everywhere by default, kept in ordinary text
with `Options.ScriptAware` (see above).

### Currency and letterlike symbols

Symbols like U+20AC (Euro sign) and U+00B0 (degree sign) are not emoji and are
not removed.

## Substitution vs. stripping

`Demojify` and `Sanitize` always strip; neither consults a replacement map.
To preserve meaning, use `DefaultReplacements()` with `Replace`, `ReplaceFile`,
or `ScanConfig.Replacements` (the CLI's `-sub`). Each substitutes mapped
sequences and then strips any residual unmapped emoji in the same pass, so no
separate `Demojify` call is needed.

With `Options.ScriptAware` (on in `SafeScanConfig`, and so in the CLI),
`ScanConfig.Replacements` strips only what script-aware removal would: an
unmapped joiner or variation selector that shapes script text is kept, and
`Finding.Matches` does not list it. `Replace` and `ReplaceFile` take no
`Options` and strip it as by default.

The 280 mapped sequences, by category: [replacements.md](replacements.md).

## Checking coverage programmatically

```go
// Check whether a specific codepoint would be removed:
removed := demojify.Demojify(string(r)) == ""

// Check whether text contains any removable codepoints:
hasEmoji := demojify.ContainsEmoji(text)
```

## Unicode versions and updates

The ranges are hex literals in `emojiRE`, not Go's `unicode` tables (which
are still at Unicode 15.0 in Go 1.26), so results do not change with the Go
toolchain. `UnicodeVersion` names the Unicode release the ranges were last
checked against: `"17.0"`.

- **New emoji are covered on arrival** when they land in a matched block.
  Every emoji Unicode 13.0 through 17.0 added falls in U+1F000–U+1FAFF, so a
  build removes emoji assigned after it was released.
- **Pinning the module version pins what is removed.** The ranges change only
  in a minor release, listed in the CHANGELOG. There is no option to select an
  older Unicode version: the matched set is the same whatever version the
  input was written against.
- **Each Unicode release (yearly, in September) is checked** against the
  official data file, `testdata/emoji-data.txt`, by `TestUnicodeEmojiData`:
  every emoji with default emoji presentation must be removed, and the kept
  set must be exactly the one listed above.

### Updating to a new Unicode version

1. `go run scripts/emojidata.go 18.0.0` -- downloads `emoji-data.txt` for that
   version into `testdata/`, dropping the comments that hold emoji glyphs.
2. `go test -run TestUnicodeEmojiData .` -- each failure names a codepoint.
3. For each: extend `emojiRE` (and the table above), or add it to the kept
   lists in `unicode_data_test.go` and to this document.
4. Set `UnicodeVersion` to the new version, then run `go test ./...`.
5. Record the change in the CHANGELOG, and review
   [compliance/EMOJI_AUDIT.md](compliance/EMOJI_AUDIT.md) for substitutions.
