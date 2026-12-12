package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kanthi/octavo/internal/format"
	"github.com/kanthi/octavo/internal/format/html"
)

func init() {
	format.Register("html", html.New)
}

func TestExamplesBuildAllModes(t *testing.T) {
	root := filepath.Join("..", "..", "examples")

	t.Run("books-only", func(t *testing.T) {
		pub := t.TempDir()
		l, err := Load(filepath.Join(root, "books-only"))
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		res, err := l.Build(BuildOptions{PublicDir: pub, Direct: true, Formats: []string{"html"}})
		if err != nil {
			for _, b := range res.Books {
				t.Logf("book %s err: %v", b.Name, b.Err)
			}
			t.Fatalf("Build: %v", err)
		}
		if len(res.Built) != 1 || res.HasHome || res.HasBlog {
			t.Fatalf("unexpected result: %+v", res)
		}
		assertFileExists(t, filepath.Join(pub, "index.html"))
		assertFileExists(t, filepath.Join(pub, "html", "Go-Notes", "index.html"))
	})

	t.Run("books-and-home", func(t *testing.T) {
		pub := t.TempDir()
		l, err := Load(filepath.Join(root, "books-and-home"))
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		res, err := l.Build(BuildOptions{PublicDir: pub, Direct: true, Formats: []string{"html"}})
		if err != nil {
			for _, b := range res.Books {
				t.Logf("book %s err: %v", b.Name, b.Err)
			}
			t.Fatalf("Build: %v", err)
		}
		if !res.HasHome || res.HasBlog || len(res.Built) != 1 {
			t.Fatalf("unexpected result: %+v", res)
		}
		assertFileExists(t, filepath.Join(pub, "index.html"))
		assertFileExists(t, filepath.Join(pub, "books", "index.html"))
		assertFileExists(t, filepath.Join(pub, "html", "Linux-Guide", "index.html"))
	})

	t.Run("books-home-blog", func(t *testing.T) {
		pub := t.TempDir()
		l, err := Load(filepath.Join(root, "books-home-blog"))
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		res, err := l.Build(BuildOptions{PublicDir: pub, Direct: true, Formats: []string{"html"}})
		if err != nil {
			for _, b := range res.Books {
				t.Logf("book %s err: %v", b.Name, b.Err)
			}
			t.Fatalf("Build: %v", err)
		}
		if !res.HasHome || !res.HasBlog || res.Posts != 2 || res.DraftPosts != 1 || len(res.Built) != 1 {
			t.Fatalf("unexpected result: %+v", res)
		}
		for _, rel := range []string{
			"index.html",
			"books/index.html",
			"html/Systems-Design/index.html",
			"blog/index.html",
			"blog/rss.xml",
			"blog/images/banner.svg",
			"blog/why-minimal-publishing-wins/index.html",
			"blog/how-octavo-organizes-posts/index.html",
			"blog/how-octavo-organizes-posts/img/architecture.svg",
			"blog/tags/octavo/index.html",
			"sitemap.xml",
		} {
			assertFileExists(t, filepath.Join(pub, filepath.FromSlash(rel)))
		}
		if _, err := os.Stat(filepath.Join(pub, "blog", "upcoming-draft", "index.html")); !os.IsNotExist(err) {
			t.Errorf("draft post should not be built without --drafts")
		}
		rss, _ := os.ReadFile(filepath.Join(pub, "blog", "rss.xml"))
		if !strings.Contains(string(rss), "How Octavo Organizes Posts and Images") {
			t.Errorf("rss.xml missing post title")
		}
	})

	t.Run("blog-only", func(t *testing.T) {
		pub := t.TempDir()
		l, err := Load(filepath.Join(root, "blog-only"))
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		res, err := l.Build(BuildOptions{PublicDir: pub, Direct: true, Formats: []string{"html"}})
		if err != nil {
			for _, b := range res.Books {
				t.Logf("book %s err: %v", b.Name, b.Err)
			}
			t.Fatalf("Build: %v", err)
		}
		if !res.HasHome || !res.HasBlog || res.Posts != 1 || len(res.Built) != 0 {
			t.Fatalf("unexpected result: %+v", res)
		}
		assertFileExists(t, filepath.Join(pub, "index.html"))
		assertFileExists(t, filepath.Join(pub, "blog", "index.html"))
		assertFileExists(t, filepath.Join(pub, "blog", "hello-blog-only", "index.html"))
		assertFileExists(t, filepath.Join(pub, "blog", "hello-blog-only", "img", "hello.svg"))
	})
	for _, themeDir := range []string{"themes/warm-paper", "themes/sidebar-studio", "themes/magazine-grid", "themes/brutalist-mono"} {
		t.Run("theme-"+filepath.Base(themeDir), func(t *testing.T) {
			pub := t.TempDir()
			l, err := Load(filepath.Join(root, "books-home-blog"))
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			l.Config.Library.Style = themeDir
			if _, err := l.Build(BuildOptions{PublicDir: pub, Direct: true, Formats: []string{"html"}}); err != nil {
				t.Fatalf("Build with %s: %v", themeDir, err)
			}
			homeBytes, _ := os.ReadFile(filepath.Join(pub, "index.html"))
			wantAttr := `data-style="` + filepath.Base(themeDir) + `"`
			if !strings.Contains(string(homeBytes), wantAttr) {
				t.Errorf("expected %s in index.html", wantAttr)
			}
		})
	}
}

func assertFileExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Errorf("expected file %s to exist: %v", path, err)
	}
}
