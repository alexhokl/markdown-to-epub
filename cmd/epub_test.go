package cmd

import (
	"archive/zip"
	"bytes"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/go-shiori/go-epub"
)

// useTempDir points os.TempDir, and go-epub's working storage, at a
// per-test directory so that nothing is written outside it.
func useTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	if err := epub.Use(epub.OsFS); err != nil {
		t.Fatalf("failed to reset go-epub storage: %v", err)
	}
	t.Cleanup(func() {
		_ = epub.Use(epub.OsFS)
	})
	return dir
}

// setGenerateOps replaces the package-level generate options for the
// duration of a test.
func setGenerateOps(t *testing.T, opts generateOptions) {
	t.Helper()
	saved := generateOps
	generateOps = opts
	t.Cleanup(func() {
		generateOps = saved
	})
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatalf("failed to encode png: %v", err)
	}
	return buf.Bytes()
}

func writeFile(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("failed to write %s: %v", path, err)
	}
}

// readEpub returns the contents of every file in the epub keyed by name.
func readEpub(t *testing.T, path string) map[string]string {
	t.Helper()
	r, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("failed to open epub %s: %v", path, err)
	}
	defer func() {
		_ = r.Close()
	}()

	files := map[string]string{}
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("failed to open %s in epub: %v", f.Name, err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("failed to read %s in epub: %v", f.Name, err)
		}
		files[f.Name] = string(b)
	}
	return files
}

// joinMatching concatenates the files whose name ends with suffix.
func joinMatching(files map[string]string, suffix string) string {
	var sb strings.Builder
	for name, content := range files {
		if strings.HasSuffix(name, suffix) {
			sb.WriteString(content)
		}
	}
	return sb.String()
}

func countMatching(files map[string]string, substr string) int {
	n := 0
	for name := range files {
		if strings.Contains(name, substr) {
			n++
		}
	}
	return n
}

// imageServer serves a png and records the User-Agent of each request.
func imageServer(t *testing.T) (*httptest.Server, func() []string) {
	t.Helper()
	img := pngBytes(t)
	var mu sync.Mutex
	var agents []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		agents = append(agents, r.UserAgent())
		mu.Unlock()
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(img)
	}))
	t.Cleanup(srv.Close)
	return srv, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), agents...)
	}
}

func TestUserAgentTransport(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.UserAgent()
	}))
	defer srv.Close()

	client := &http.Client{Transport: &userAgentTransport{userAgent: "test-agent/1.0", base: http.DefaultTransport}}
	req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}
	req.Header.Set("User-Agent", "Go-http-client/1.1")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	_ = resp.Body.Close()

	if got != "test-agent/1.0" {
		t.Errorf("User-Agent = %q, want %q", got, "test-agent/1.0")
	}
	if ua := req.Header.Get("User-Agent"); ua != "Go-http-client/1.1" {
		t.Errorf("original request was modified: User-Agent = %q", ua)
	}
}

func TestCreateEpub(t *testing.T) {
	dir := useTempDir(t)
	srv, agents := imageServer(t)

	localImage := filepath.Join(dir, "local.png")
	writeFile(t, localImage, pngBytes(t))

	output := filepath.Join(dir, "out.epub")
	setGenerateOps(t, generateOptions{epubFilename: output, language: "ja", author: "Someone"})

	htmlContent := `<h1 id="hello">Hello</h1><p><img src="` + localImage + `" alt="local" /><img src="` + srv.URL + `/remote.png" alt="remote" /></p>`
	if err := createEpub("My Book", htmlContent); err != nil {
		t.Fatalf("createEpub returned error: %v", err)
	}

	files := readEpub(t, output)
	opf := joinMatching(files, ".opf")
	for _, want := range []string{"My Book", "Someone", "<dc:language>ja</dc:language>"} {
		if !strings.Contains(opf, want) {
			t.Errorf("package document does not contain %q", want)
		}
	}
	if _, ok := files["EPUB/xhtml/cover.xhtml"]; !ok {
		t.Errorf("cover page missing, files: %v", keys(files))
	}
	if css := joinMatching(files, "style.css"); !strings.Contains(css, strings.TrimSpace(defaultCSS)[:20]) {
		t.Errorf("embedded CSS missing from epub")
	}
	if n := countMatching(files, "images/"); n != 2 {
		t.Errorf("got %d images in epub, want 2; files: %v", n, keys(files))
	}

	ua := agents()
	if len(ua) == 0 {
		t.Fatal("remote image was not requested")
	}
	for _, a := range ua {
		if a != epubUserAgent {
			t.Errorf("image request User-Agent = %q, want %q", a, epubUserAgent)
		}
	}
}

func TestCreateEpubSplit(t *testing.T) {
	dir := useTempDir(t)
	output := filepath.Join(dir, "out.epub")
	setGenerateOps(t, generateOptions{epubFilename: output, language: "en", splitLevel: 2})

	htmlContent := `<p>intro</p><h2 id="one">One</h2><p>a</p><h2 id="two">Two</h2><p>b</p>`
	if err := createEpub("Book", htmlContent); err != nil {
		t.Fatalf("createEpub returned error: %v", err)
	}

	files := readEpub(t, output)
	for _, name := range []string{"section0001.xhtml", "section0002.xhtml", "section0003.xhtml"} {
		if _, ok := files["EPUB/xhtml/"+name]; !ok {
			t.Errorf("%s missing, files: %v", name, keys(files))
		}
	}
	nav := joinMatching(files, "nav.xhtml")
	for _, want := range []string{introductionTitle, "One", "Two"} {
		if !strings.Contains(nav, want) {
			t.Errorf("navigation does not contain %q", want)
		}
	}
}

func TestCreateEpubWriteError(t *testing.T) {
	dir := useTempDir(t)
	setGenerateOps(t, generateOptions{epubFilename: filepath.Join(dir, "missing", "out.epub"), language: "en"})

	err := createEpub("Book", "<p>text</p>")
	if err == nil || !strings.Contains(err.Error(), "failed to write epub file") {
		t.Errorf("createEpub error = %v, want write error", err)
	}
}

func TestCreateEpubTempDirError(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", filepath.Join(dir, "missing"))
	if err := epub.Use(epub.OsFS); err != nil {
		t.Fatalf("failed to reset go-epub storage: %v", err)
	}
	t.Cleanup(func() {
		_ = epub.Use(epub.OsFS)
	})
	output := filepath.Join(dir, "out.epub")
	setGenerateOps(t, generateOptions{epubFilename: output, language: "en"})

	if err := createEpub("Book", "<p>text</p>"); err == nil {
		t.Error("createEpub with a missing temp directory: expected an error")
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Errorf("epub file should not be written, stat error = %v", err)
	}
}

func TestRunGenerate(t *testing.T) {
	dir := useTempDir(t)
	writeFile(t, filepath.Join(dir, "pic.png"), pngBytes(t))
	input := filepath.Join(dir, "notes.md")
	writeFile(t, input, []byte("# Notes Title\n\n⭕ yes\n\n## Part A\n\n![pic](pic.png)\n\n[to B](#part-b)\n\n## Part B\n\ntext\n"))

	tests := []struct {
		name      string
		opts      generateOptions
		wantTitle string
		contains  []string
		excludes  []string
	}{
		{
			name:      "title from heading and emoji replaced",
			opts:      generateOptions{language: "en"},
			wantTitle: "Notes Title",
			contains:  []string{"○ yes"},
			excludes:  []string{"⭕"},
		},
		{
			name:      "explicit title and emoji kept",
			opts:      generateOptions{language: "en", title: "Custom", emoji: true},
			wantTitle: "Custom",
			contains:  []string{"⭕ yes"},
		},
		{
			name:      "split into chapters",
			opts:      generateOptions{language: "en", splitLevel: 2},
			wantTitle: "Notes Title",
			contains:  []string{`href="section0003.xhtml#part-b"`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := tt.opts
			opts.markdownFilename = input
			opts.epubFilename = filepath.Join(t.TempDir(), "out.epub")
			setGenerateOps(t, opts)

			if err := runGenerate(generateCmd, nil); err != nil {
				t.Fatalf("runGenerate returned error: %v", err)
			}

			files := readEpub(t, opts.epubFilename)
			if opf := joinMatching(files, ".opf"); !strings.Contains(opf, "<dc:title>"+tt.wantTitle+"</dc:title>") {
				t.Errorf("title %q not found in package document", tt.wantTitle)
			}
			body := joinMatching(files, ".xhtml")
			for _, want := range tt.contains {
				if !strings.Contains(body, want) {
					t.Errorf("epub content does not contain %q", want)
				}
			}
			for _, unwanted := range tt.excludes {
				if strings.Contains(body, unwanted) {
					t.Errorf("epub content unexpectedly contains %q", unwanted)
				}
			}
			if n := countMatching(files, "images/"); n != 1 {
				t.Errorf("got %d images in epub, want 1", n)
			}
		})
	}
}

func TestRunGenerateTitleFromFilename(t *testing.T) {
	dir := useTempDir(t)
	input := filepath.Join(dir, "my-notes.md")
	writeFile(t, input, []byte("no heading here\n"))
	output := filepath.Join(dir, "out.epub")
	setGenerateOps(t, generateOptions{markdownFilename: input, epubFilename: output, language: "en"})

	if err := runGenerate(generateCmd, nil); err != nil {
		t.Fatalf("runGenerate returned error: %v", err)
	}
	if opf := joinMatching(readEpub(t, output), ".opf"); !strings.Contains(opf, "<dc:title>my-notes</dc:title>") {
		t.Errorf("title from filename not found in package document")
	}
}

func TestRunGenerateErrors(t *testing.T) {
	dir := useTempDir(t)
	input := filepath.Join(dir, "in.md")
	writeFile(t, input, []byte("# T\n"))
	existing := filepath.Join(dir, "existing.epub")
	writeFile(t, existing, []byte("old"))
	unreadable := filepath.Join(dir, "unreadable.md")
	writeFile(t, unreadable, []byte("# T\n"))
	if err := os.Chmod(unreadable, 0o000); err != nil {
		t.Fatalf("failed to change mode: %v", err)
	}
	_, readErr := os.ReadFile(unreadable)

	tests := []struct {
		name    string
		opts    generateOptions
		wantErr string
	}{
		{"missing input", generateOptions{markdownFilename: filepath.Join(dir, "none.md"), epubFilename: filepath.Join(dir, "a.epub")}, "does not exist"},
		{"existing output", generateOptions{markdownFilename: input, epubFilename: existing}, "already exists"},
		{"unreadable input", generateOptions{markdownFilename: unreadable, epubFilename: filepath.Join(dir, "b.epub")}, "failed to read markdown file"},
		{"unwritable output", generateOptions{markdownFilename: input, epubFilename: filepath.Join(dir, "missing", "c.epub")}, "failed to create epub"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.opts.markdownFilename == unreadable && readErr == nil {
				t.Skip("file mode does not prevent reading (running as root?)")
			}
			setGenerateOps(t, tt.opts)
			err := runGenerate(generateCmd, nil)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("runGenerate error = %v, want error containing %q", err, tt.wantErr)
			}
		})
	}
	if b, err := os.ReadFile(existing); err != nil || string(b) != "old" {
		t.Errorf("existing epub was modified: %q, %v", b, err)
	}
}

func TestExecuteGenerate(t *testing.T) {
	dir := useTempDir(t)
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	setGenerateOps(t, generateOps)

	input := filepath.Join(dir, "in.md")
	writeFile(t, input, []byte("# Title\n\nbody\n"))
	output := filepath.Join(dir, "out.epub")

	rootCmd.SetArgs([]string{"generate", "-i", input, "-o", output, "-a", "Author", "-l", "ja"})
	t.Cleanup(func() {
		rootCmd.SetArgs(nil)
	})
	Execute()

	opf := joinMatching(readEpub(t, output), ".opf")
	for _, want := range []string{"<dc:title>Title</dc:title>", "Author", "<dc:language>ja</dc:language>"} {
		if !strings.Contains(opf, want) {
			t.Errorf("package document does not contain %q", want)
		}
	}
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestCreateEpubRemovesTempCSS(t *testing.T) {
	dir := useTempDir(t)
	setGenerateOps(t, generateOptions{epubFilename: filepath.Join(dir, "out.epub"), language: "en"})

	if err := createEpub("Book", "<p>text</p>"); err != nil {
		t.Fatalf("createEpub returned error: %v", err)
	}
	leftovers, err := filepath.Glob(filepath.Join(dir, "epub-style-*.css"))
	if err != nil {
		t.Fatalf("failed to glob temp directory: %v", err)
	}
	if len(leftovers) != 0 {
		t.Errorf("temp CSS files not removed: %v", leftovers)
	}
}

func TestRemoveFile(t *testing.T) {
	dir := t.TempDir()

	existing := filepath.Join(dir, "existing.css")
	writeFile(t, existing, []byte("body {}"))
	if err := removeFile(existing); err != nil {
		t.Errorf("removeFile(existing) = %v, want nil", err)
	}
	if _, err := os.Stat(existing); !os.IsNotExist(err) {
		t.Errorf("file should be removed, stat error = %v", err)
	}

	if err := removeFile(filepath.Join(dir, "missing.css")); err != nil {
		t.Errorf("removeFile(missing) = %v, want nil", err)
	}

	nonEmpty := filepath.Join(dir, "non-empty")
	if err := os.Mkdir(nonEmpty, 0o700); err != nil {
		t.Fatalf("failed to create directory: %v", err)
	}
	writeFile(t, filepath.Join(nonEmpty, "child.css"), []byte("body {}"))
	err := removeFile(nonEmpty)
	if err == nil || !strings.Contains(err.Error(), "failed to remove") {
		t.Errorf("removeFile(non-empty directory) = %v, want removal error", err)
	}
}
