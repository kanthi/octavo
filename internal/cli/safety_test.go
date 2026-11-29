package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A full build empties the output folder, so settings that would make it
// the book's own folder, or one holding it, are refused before anything is
// deleted.
func TestOutputDirMustNotHoldTheBook(t *testing.T) {
	for _, output := range []string{".", "..", "./", "sub/..", "/"} {
		parent := t.TempDir()
		dir := filepath.Join(parent, "book")
		run(t, "new", dir)
		appendConfig(t, dir, "\noutput-dir: "+output+"\n")
		var out, errOut bytes.Buffer
		if code := Run([]string{"render", "--dir", dir}, &out, &errOut); code == 0 {
			t.Errorf("output-dir %q: render should fail", output)
		}
		for _, file := range []string{filepath.Join(dir, "octavo.yml"), filepath.Join(dir, "index.md")} {
			if _, err := os.Stat(file); err != nil {
				t.Errorf("output-dir %q: %s is gone", output, file)
			}
		}
	}

	// An absolute folder elsewhere is fine.
	dir, site := t.TempDir(), filepath.Join(t.TempDir(), "site")
	run(t, "new", dir)
	appendConfig(t, dir, "\noutput-dir: "+site+"\n")
	run(t, "render", "--dir", dir)
	contains(t, "absolute output-dir", read(t, site, "index.html"), "Preface")
}

// Files named in the settings are read only from inside the book folder.
func TestSettingsFilesStayInsideTheBook(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "secret.html")
	os.WriteFile(outside, []byte("<p>secret</p>"), 0o644)
	cases := map[string]string{
		"template":    "format:\n  html:\n    template: " + outside + "\n",
		"template ..": "format:\n  html:\n    template: ../secret.html\n",
		"epub css":    "format:\n  epub:\n    css: [../secret.css]\n",
		"pdf css":     "format:\n  pdf:\n    engine: chrome\n    css: [../secret.css]\n    command: cp {input} {output}\n",
	}
	for name, yaml := range cases {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "octavo.yml"), []byte("book:\n  title: T\n  chapters: [index.md]\n"+yaml), 0o644)
		os.WriteFile(filepath.Join(dir, "index.md"), []byte("# Hi\n"), 0o644)
		var out, errOut bytes.Buffer
		if code := Run([]string{"render", "--dir", dir, "--to", "all"}, &out, &errOut); code == 0 {
			t.Errorf("%s: render should fail", name)
		} else if !strings.Contains(errOut.String(), "outside the book folder") {
			t.Errorf("%s: render failed for another reason:\n%s", name, errOut.String())
		}
	}

	// git would read a version's ref starting with "-" as an option.
	dir := t.TempDir()
	run(t, "new", dir)
	appendConfig(t, dir, "\nversions:\n  - label: Now\n  - label: Old\n    ref: --output=x\n")
	var out, errOut bytes.Buffer
	if code := Run([]string{"render", "--dir", dir}, &out, &errOut); code == 0 || !strings.Contains(errOut.String(), "cannot start with") {
		t.Errorf("ref starting with -: %d\n%s", code, errOut.String())
	}
}

// Publish settings that git or rsync would read as options are refused.
func TestPublishRefusesOptionLikeValues(t *testing.T) {
	cases := map[string]string{
		"rsync target":    "  site:\n    type: rsync\n    target: -e=touch\n",
		"gh-pages remote": "  site:\n    type: gh-pages\n    remote: --upload-pack=touch\n",
		"gh-pages branch": "  site:\n    type: gh-pages\n    branch: -x\n",
	}
	for name, yaml := range cases {
		dir := t.TempDir()
		run(t, "new", dir)
		appendConfig(t, dir, "\npublish:\n"+yaml)
		var out, errOut bytes.Buffer
		if code := Run([]string{"publish", "--dir", dir}, &out, &errOut); code == 0 {
			t.Errorf("%s: publish should fail", name)
		} else if !strings.Contains(errOut.String(), "cannot start with") && !strings.Contains(errOut.String(), "must be a remote") && !strings.Contains(errOut.String(), "not a usable branch") {
			t.Errorf("%s: publish failed for another reason:\n%s", name, errOut.String())
		}
	}
}

// Single-file formats must write a plain file name inside the output folder,
// never a path that escapes it.
func TestOutputFileMustBePlainName(t *testing.T) {
	cases := map[string]string{
		"epub ..":  "format:\n  epub:\n    output-file: ../escape.epub\n",
		"epub sub": "format:\n  epub:\n    output-file: sub/book.epub\n",
		"pdf ..":   "format:\n  pdf:\n    output-file: ../escape.pdf\n",
		"pdf css":  "format:\n  pdf:\n    paper: \"A4 </style><script>x()</script>\"\n",
	}
	for name, yaml := range cases {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "octavo.yml"), []byte("book:\n  title: T\n  chapters: [index.md]\n"+yaml), 0o644)
		os.WriteFile(filepath.Join(dir, "index.md"), []byte("# Hi\n"), 0o644)
		var out, errOut bytes.Buffer
		if code := Run([]string{"render", "--dir", dir, "--to", "all"}, &out, &errOut); code == 0 {
			t.Errorf("%s: render should fail", name)
		}
	}
}

// A library's output-dir must obey the same safety checks as a book's.
func TestLibraryOutputDirGuard(t *testing.T) {
	for _, bad := range []string{"/", ".", ".."} {
		lib := filepath.Join(t.TempDir(), "lib")
		run(t, "new", "--library", lib, "--books", "Go")
		cfg := filepath.Join(lib, "octavo-library.yml")
		text := strings.Replace(read(t, cfg), "output-dir: public", "output-dir: "+bad, 1)
		os.WriteFile(cfg, []byte(text), 0o644)
		var out, errOut bytes.Buffer
		if code := Run([]string{"render", "--dir", lib}, &out, &errOut); code == 0 {
			t.Errorf("library output-dir %q: render should fail", bad)
		}
	}
}
