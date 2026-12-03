package cmd

import (
	"strings"
	"testing"
)

func TestGithubSlug(t *testing.T) {
	tests := map[string]string{
		"Chapter 1":                   "chapter-1",
		"noun (affirmative/negative)": "noun-affirmativenegative",
		"は and が to stress":           "は-and-が-to-stress",
		"subordinate clauses (従属節)":   "subordinate-clauses-従属節",
		"someone's actions":           "someones-actions",
		"snake_case and-hyphen":       "snake_case-and-hyphen",
	}
	for in, want := range tests {
		if got := githubSlug(in); got != want {
			t.Errorf("githubSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGithubHeadingIDs(t *testing.T) {
	in := `<h2 id="chapter-1">Chapter 1</h2><h3 id="heading">は</h3><h3 id="heading-1">は</h3><h3 id="a">A &amp; <code>B</code></h3>`
	got := githubHeadingIDs(in)
	for _, want := range []string{`id="chapter-1"`, `id="は"`, `id="は-1"`, `id="a--b"`} {
		if !strings.Contains(got, want) {
			t.Errorf("githubHeadingIDs output %q does not contain %q", got, want)
		}
	}
}

func TestSplitChapters(t *testing.T) {
	in := `<ul><li><a href="#chapter-1">Chapter 1</a></li><li><a href="#%E3%81%AF">は</a></li></ul>
<hr />
<h2 id="chapter-1">Chapter 1</h2>
<p><a href="#は">later</a></p>
<h2 id="chapter-2">Chapter 2</h2>
<h3 id="は">は</h3>
<p><a href="#は">same chapter</a></p>`

	chapters := splitChapters(in, 2)
	if len(chapters) != 3 {
		t.Fatalf("got %d chapters, want 3", len(chapters))
	}

	wantTitles := []string{introductionTitle, "Chapter 1", "Chapter 2"}
	for i, c := range chapters {
		if c.title != wantTitles[i] {
			t.Errorf("chapter %d title = %q, want %q", i, c.title, wantTitles[i])
		}
	}

	intro := chapters[0].body
	if strings.Contains(intro, "<hr") {
		t.Errorf("trailing <hr /> not removed: %q", intro)
	}
	if !strings.Contains(intro, `href="section0002.xhtml#chapter-1"`) {
		t.Errorf("link to chapter 1 not rewritten: %q", intro)
	}
	if !strings.Contains(intro, `href="section0003.xhtml#%E3%81%AF"`) {
		t.Errorf("percent-encoded link not rewritten: %q", intro)
	}
	if !strings.Contains(chapters[1].body, `href="section0003.xhtml#は"`) {
		t.Errorf("cross-chapter link not rewritten: %q", chapters[1].body)
	}
	if !strings.Contains(chapters[2].body, `href="#は"`) {
		t.Errorf("same-chapter link should stay unchanged: %q", chapters[2].body)
	}
}

func TestSplitChaptersNoIntroduction(t *testing.T) {
	in := `<h1 id="one">One</h1><p>a</p><h1 id="two">Two</h1><p>b</p>`
	chapters := splitChapters(in, 1)
	if len(chapters) != 2 || chapters[0].title != "One" || chapters[1].title != "Two" {
		t.Fatalf("unexpected chapters: %+v", chapters)
	}
}

func TestValidateGenerateOptionsSplitLevel(t *testing.T) {
	for _, level := range []int{-1, 7} {
		opts := generateOptions{markdownFilename: "split_test.go", epubFilename: "missing.epub", splitLevel: level}
		if err := validateGenerateOptions(opts); err == nil {
			t.Errorf("split level %d: expected an error", level)
		}
	}
}
