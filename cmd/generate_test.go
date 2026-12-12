package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplaceEmoji(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"circle with selector", "⭕️ 正しい", "○ 正しい"},
		{"circle without selector", "⭕ 正しい", "○ 正しい"},
		{"cross with selector", "❌️ 違う", "× 違う"},
		{"cross without selector", "❌ 違う", "× 違う"},
		{"stray selector", "a️b", "ab"},
		{"arrows unchanged", "← → ↑ ↓", "← → ↑ ↓"},
		{"plain text unchanged", "食べる", "食べる"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := replaceEmoji(tt.input); got != tt.want {
				t.Errorf("replaceEmoji(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestValidateGenerateOptions(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "in.md")
	existing := filepath.Join(dir, "existing.epub")
	for _, p := range []string{input, existing} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatalf("failed to write %s: %v", p, err)
		}
	}
	missing := filepath.Join(dir, "missing.epub")

	tests := []struct {
		name    string
		opts    generateOptions
		wantErr bool
	}{
		{"valid", generateOptions{markdownFilename: input, epubFilename: missing}, false},
		{"valid split level", generateOptions{markdownFilename: input, epubFilename: missing, splitLevel: 6}, false},
		{"missing input", generateOptions{markdownFilename: filepath.Join(dir, "none.md"), epubFilename: missing}, true},
		{"existing output", generateOptions{markdownFilename: input, epubFilename: existing}, true},
		{"existing output with overwrite", generateOptions{markdownFilename: input, epubFilename: existing, overwrite: true}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateGenerateOptions(tt.opts)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateGenerateOptions() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestConvertMarkdownToHTML(t *testing.T) {
	input := "# Title\n\nline one\nline two\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n~~gone~~\n\n```go\nfunc main() {}\n```\n"
	got, err := convertMarkdownToHTML([]byte(input))
	if err != nil {
		t.Fatalf("convertMarkdownToHTML returned error: %v", err)
	}
	for _, want := range []string{
		`<h1 id="title">Title</h1>`,
		"line one<br />",
		"<table>",
		"<del>gone</del>",
		"<pre ",
		`<span style="color:#000;font-weight:bold">func</span>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output does not contain %q:\n%s", want, got)
		}
	}
}

func TestResolveLocalImageSrcs(t *testing.T) {
	dir := filepath.Join("base", "dir")
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"relative", `<img src="a.png" alt="a" />`, `<img src="` + filepath.Join(dir, "a.png") + `" alt="a" />`},
		{"relative with parent", `<p><img alt="b" src="../b.png" /></p>`, `<p><img alt="b" src="` + filepath.Join("base", "b.png") + `" /></p>`},
		{"http", `<img src="http://example.com/a.png" />`, `<img src="http://example.com/a.png" />`},
		{"https", `<img src="https://example.com/a.png" />`, `<img src="https://example.com/a.png" />`},
		{"absolute", `<img src="/abs/a.png" />`, `<img src="/abs/a.png" />`},
		{"no image", `<a href="a.png">a</a>`, `<a href="a.png">a</a>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolveLocalImageSrcs(tt.input, dir); got != tt.want {
				t.Errorf("resolveLocalImageSrcs(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestExtractTitleFromMarkdown(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"first line", "# Title\n\ntext", "Title"},
		{"after text", "intro\n\n  # Indented Title  \n# Second", "Indented Title"},
		{"only h2", "## Sub\ntext", ""},
		{"no space", "#hashtag", ""},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := extractTitleFromMarkdown(tt.input); got != tt.want {
				t.Errorf("extractTitleFromMarkdown(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestGenerateCoverPage(t *testing.T) {
	got := generateCoverPage("My Book")
	if !strings.Contains(got, `<h1 class="cover-title">My Book</h1>`) || !strings.Contains(got, `class="cover-page"`) {
		t.Errorf("unexpected cover page: %q", got)
	}
}
