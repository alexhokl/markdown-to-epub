package cmd

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

const introductionTitle = "Introduction"

// chapter is one EPUB section produced by splitting the rendered HTML.
type chapter struct {
	title    string
	filename string
	body     string
}

var (
	headingRe = regexp.MustCompile(`(?s)<(h[1-6]) id="[^"]*">(.*?)</h[1-6]>`)
	tagRe     = regexp.MustCompile(`<[^>]+>`)
	idRe      = regexp.MustCompile(`\bid="([^"]+)"`)
	hrefRe    = regexp.MustCompile(`href="#([^"]+)"`)
	trailHrRe = regexp.MustCompile(`\s*<hr\s*/?>\s*$`)
)

// githubSlug mimics GitHub's heading anchors: lower-case, keep letters,
// numbers, marks, "_" and "-", turn each space into "-" and drop the rest.
func githubSlug(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		switch {
		case r == ' ':
			b.WriteRune('-')
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r):
			b.WriteRune(r)
		}
	}
	return b.String()
}

// headingText returns the plain text of a heading's inner HTML.
func headingText(innerHTML string) string {
	return strings.TrimSpace(html.UnescapeString(tagRe.ReplaceAllString(innerHTML, "")))
}

// githubHeadingIDs replaces goldmark's ASCII-only heading ids with
// GitHub-style ones (keeping non-ASCII text), adding -1, -2... to duplicates,
// so that links written for GitHub-rendered Markdown resolve.
func githubHeadingIDs(htmlContent string) string {
	seen := map[string]int{}
	return headingRe.ReplaceAllStringFunc(htmlContent, func(match string) string {
		parts := headingRe.FindStringSubmatch(match)
		slug := githubSlug(headingText(parts[2]))
		id := slug
		if n, ok := seen[slug]; ok {
			id = fmt.Sprintf("%s-%d", slug, n)
		}
		seen[slug]++
		return fmt.Sprintf(`<%s id="%s">%s</%s>`, parts[1], html.EscapeString(id), parts[2], parts[1])
	})
}

// splitChapters cuts the rendered HTML at every heading of the given level
// (1-6). Content before the first such heading becomes an "Introduction"
// section. A trailing <hr /> before a cut is dropped, and internal #anchor
// links are rewritten to point at the chapter file holding the anchor.
func splitChapters(htmlContent string, level int) []chapter {
	startRe := regexp.MustCompile(fmt.Sprintf(`<h%d[ >]`, level))
	titleRe := regexp.MustCompile(fmt.Sprintf(`(?s)^<h%d[^>]*>(.*?)</h%d>`, level, level))

	starts := []int{0}
	for _, loc := range startRe.FindAllStringIndex(htmlContent, -1) {
		if loc[0] > 0 {
			starts = append(starts, loc[0])
		}
	}

	var chapters []chapter
	for i, start := range starts {
		end := len(htmlContent)
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		body := trailHrRe.ReplaceAllString(htmlContent[start:end], "")
		if strings.TrimSpace(body) == "" {
			continue
		}
		title := introductionTitle
		if m := titleRe.FindStringSubmatch(body); m != nil {
			title = headingText(m[1])
		}
		chapters = append(chapters, chapter{
			title:    title,
			filename: fmt.Sprintf("section%04d.xhtml", len(chapters)+1),
			body:     body,
		})
	}

	return rewriteAnchorLinks(chapters)
}

// rewriteAnchorLinks points each href="#id" at the chapter file that defines
// the id, when that is a different chapter.
func rewriteAnchorLinks(chapters []chapter) []chapter {
	owner := map[string]string{}
	for _, c := range chapters {
		for _, m := range idRe.FindAllStringSubmatch(c.body, -1) {
			owner[html.UnescapeString(m[1])] = c.filename
		}
	}

	for i := range chapters {
		self := chapters[i].filename
		chapters[i].body = hrefRe.ReplaceAllStringFunc(chapters[i].body, func(match string) string {
			raw := hrefRe.FindStringSubmatch(match)[1]
			id, err := url.PathUnescape(html.UnescapeString(raw))
			if err != nil {
				return match
			}
			if f, ok := owner[id]; ok && f != self {
				return `href="` + f + `#` + raw + `"`
			}
			return match
		})
	}
	return chapters
}
