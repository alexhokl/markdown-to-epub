# markdown-to-epub

A command-line tool to convert Markdown files to EPUB format.

## Usage

```bash
markdown-to-epub generate -i input.md -o output.epub
```

### Options

- `-i, --input` - Path to the markdown file (required)
- `-o, --output` - Path to output epub file (required)
- `-t, --title` - Title of the book (defaults to first H1 heading or filename)
- `-l, --language` - Language code, e.g., `en`, `ja`, `zh` (default: `en`)
- `-a, --author` - Author of the book
- `-s, --split-level` - Start a new section (chapter) at each heading of this
  level, 1 to 6 (default: `0`, a single section)
- `-f, --overwrite` - Overwrite existing epub file
- `--emoji` - Keep emoji as they are. By default, emoji that e-readers such as
  Kobo cannot draw are replaced: ⭕ with ○ and ❌ with ×, and U+FE0F is removed

## Chapters

By default the whole file becomes one EPUB section, so a reader's table of
contents shows a single entry. With `-s 2`, every `##` heading starts a new
section listed in the table of contents; content before the first `##` heading
becomes an "Introduction" section:

```bash
markdown-to-epub generate -i notes.md -o notes.epub -s 2
```

Heading anchors follow GitHub's style (non-ASCII text such as Japanese is
kept), and links to headings in other sections are rewritten to point at the
right section.

## Japanese Language Support

This tool includes the embedded Noto Sans JP font for proper Japanese character
rendering. When generating Japanese content, use the `-l ja` flag:

```bash
markdown-to-epub generate -i japanese.md -o output.epub -l ja
```

## Agent skill

[`skills/markdown-to-epub/`](skills/markdown-to-epub) is an Agent Skill that
teaches a coding agent to drive the `markdown-to-epub` CLI. Install it into
`~/.agents/skills` and `~/.claude/skills` with `task install-skill`.
