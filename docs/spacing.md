# Spacing Around Emoji

What `demojify -fix` and `-sub` do to the spaces around an emoji. The tests read
the tables on this page, so they are what the tool does, and
[a released table does not change](#changing-a-table).

## Rules

1. Only spacing that touches the emoji changes. The rest of the line stays as it
   is: alignment, and spaces inside strings.
2. `-fix` leaves one space where the emoji stood between two words, and none at
   the start or end of a line, inside quotes or brackets, or before punctuation.
   It never adds a space.
3. `-sub` puts text in the emoji's place. Two or more spaces beside it become
   one.
4. Indentation stays. So do tabs, which separate columns.
5. Spaces at the end of a line that held an emoji are trimmed, except a Markdown
   line break. An [`.editorconfig`](cli.md#editorconfig) can say otherwise.

`ScanDir` and `FixDir` follow the same rules. Functions that take a string
(`Sanitize`, `SanitizeSafe`, `Demojify`, `Replace` and the others) do not: they
remove or replace the emoji and leave every space where it was, unless
`NormalizeWhitespace` is set.

## Notation

`<emoji>` stands for an emoji, with `[PASS]` as its text. `<space>` and `<tab>`
are written out where they would be hard to see. Everything else is literal:
`\n` is a backslash and an `n`, as in source code. The result of `-fix` is the
same for every emoji, whether one codepoint or a sequence such as a flag or a
family, and for `-sub` with an emoji that has no text equivalent.

## Cases in v1.4.0

| Before | `-fix` | `-sub` |
|--------|--------|--------|
| `tests <emoji> pass` | `tests pass` | `tests [PASS] pass` |
| `tests  <emoji>  pass` | `tests pass` | `tests [PASS] pass` |
| `tests <emoji>pass` | `tests pass` | `tests [PASS]pass` |
| `tests<emoji> pass` | `tests pass` | `tests[PASS] pass` |
| `tests<emoji>pass` | `testspass` | `tests[PASS]pass` |
| `<emoji> done` | `done` | `[PASS] done` |
| `<emoji>  done` | `done` | `[PASS] done` |
| `<emoji>done` | `done` | `[PASS]done` |
| `done <emoji>` | `done` | `done [PASS]` |
| `done<emoji>` | `done` | `done[PASS]` |
| `<emoji>` | (empty line) | `[PASS]` |
| `<space><space><emoji>` | (empty line) | `<space><space>[PASS]` |
| `<space><space><emoji> item` | `<space><space>item` | `<space><space>[PASS] item` |
| `<tab><emoji> item` | `<tab>item` | `<tab>[PASS] item` |
| `- <emoji> item` | `- item` | `- [PASS] item` |
| `- [ ] <emoji> task` | `- [ ] task` | `- [ ] [PASS] task` |
| `1. <emoji> item` | `1. item` | `1. [PASS] item` |
| `# <emoji> Title` | `# Title` | `# [PASS] Title` |
| `# Title <emoji>` | `# Title` | `# Title [PASS]` |
| `#<emoji> Title` | `# Title` | `#[PASS] Title` |
| `> <emoji> note` | `> note` | `> [PASS] note` |
| `// <emoji> note` | `// note` | `// [PASS] note` |
| `x = 1 // <emoji>` | `x = 1 //` | `x = 1 // [PASS]` |
| `Status:<emoji> ok` | `Status: ok` | `Status:[PASS] ok` |
| `<emoji><emoji> done` | `done` | `[PASS] done` |
| `<emoji> <emoji> done` | `done` | `[PASS] done` |
| `a <emoji> <emoji> b` | `a b` | `a [PASS] b` |
| `a<emoji> <emoji>b` | `a b` | `a[PASS]b` |
| `a <emoji>, <emoji> b` | `a, b` | `a [PASS], [PASS] b` |
| `<emoji> a <emoji> b <emoji>` | `a b` | `[PASS] a [PASS] b [PASS]` |
| `"<emoji> ok"` | `"ok"` | `"[PASS] ok"` |
| `"ok <emoji>"` | `"ok"` | `"ok [PASS]"` |
| `"<emoji>"` | `""` | `"[PASS]"` |
| `'<emoji> ok'` | `'ok'` | `'[PASS] ok'` |
| `"a", "<emoji> b", "c <emoji>"` | `"a", "b", "c"` | `"a", "[PASS] b", "c [PASS]"` |
| `say <emoji>"hi"` | `say "hi"` | `say [PASS]"hi"` |
| `"hi"<emoji> she said` | `"hi" she said` | `"hi"[PASS] she said` |
| `(<emoji> ok)` | `(ok)` | `([PASS] ok)` |
| `(ok <emoji>)` | `(ok)` | `(ok [PASS])` |
| `[<emoji> ok](url)` | `[ok](url)` | `[[PASS] ok](url)` |
| `{ <emoji> ok }` | `{ ok }` | `{ [PASS] ok }` |
| `( <emoji> )` | `( )` | `( [PASS] )` |
| `**<emoji> ok**` | `**ok**` | `**[PASS] ok**` |
| `**ok <emoji>**` | `**ok**` | `**ok [PASS]**` |
| `_ok <emoji>_` | `_ok_` | `_ok [PASS]_` |
| `<b><emoji> ok</b>` | `<b>ok</b>` | `<b>[PASS] ok</b>` |
| `<b>ok <emoji></b>` | `<b>ok</b>` | `<b>ok [PASS]</b>` |
| `done <emoji>.` | `done.` | `done [PASS].` |
| `done <emoji>, next` | `done, next` | `done [PASS], next` |
| `done <emoji>!` | `done!` | `done [PASS]!` |
| `Legend <emoji>: pass` | `Legend: pass` | `Legend [PASS]: pass` |
| `edit <emoji>.env` | `edit .env` | `edit [PASS].env` |
| `print("ok <emoji>\n")` | `print("ok\n")` | `print("ok [PASS]\n")` |
| `print("\n<emoji> ok")` | `print("\nok")` | `print("\n[PASS] ok")` |
| `"say \"<emoji> ok\""` | `"say \"ok\""` | `"say \"[PASS] ok\""` |
| `"say \"ok <emoji>\""` | `"say \"ok\""` | `"say \"ok [PASS]\""` |
| `a   = "x    y <emoji>"   // note` | `a   = "x    y"   // note` | `a   = "x    y [PASS]"   // note` |
| `a   = 1   // <emoji> note  two` | `a   = 1   // note  two` | `a   = 1   // [PASS] note  two` |
| `\| <emoji> \| b    \|` | `\| \| b    \|` | `\| [PASS] \| b    \|` |
| `\| a <emoji> \| b    \|` | `\| a \| b    \|` | `\| a [PASS] \| b    \|` |
| `a<tab><emoji><tab>b` | `a<tab><tab>b` | `a<tab>[PASS]<tab>b` |
| `a<tab><emoji> b` | `a<tab>b` | `a<tab>[PASS] b` |
| `a <emoji> b<space><space>` | `a b` | `a [PASS] b` |
| `a <emoji><space><space>` | `a` | `a [PASS]` |
| `no  emoji  here<space>` | `no  emoji  here<space>` | `no  emoji  here<space>` |

## Markdown cases in v1.4.0

In a `.md` or `.markdown` file, two or more spaces at the end of a line are a
line break and stay. The cases above give the same result there, except the two
that end in two spaces.

| Before | `-fix` | `-sub` |
|--------|--------|--------|
| `a <emoji> b<space><space>` | `a b<space><space>` | `a [PASS] b<space><space>` |
| `a <emoji><space><space>` | `a<space><space>` | `a [PASS]<space><space>` |
| `a<space><space><emoji>` | `a` | `a [PASS]` |
| `a <emoji> b<space>` | `a b` | `a [PASS] b` |
| `<emoji><space><space>` | (empty line) | `[PASS]<space><space>` |

## Changing a table

A table of a released version is a promise to everyone who runs the tool, so its
rows are fixed: a test holds a checksum of each one. Add new cases as a new
table under its own heading, such as "Cases in v1.5.0", with its own checksum in
`spacing_test.go`.
