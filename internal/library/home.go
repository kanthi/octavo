package library

import (
	"bytes"
	_ "embed"
	"html/template"
	"os"
	"path/filepath"
	"strings"

	"github.com/kanthi/octavo/internal/format/fonts"
	"github.com/kanthi/octavo/internal/fsutil"
	"github.com/kanthi/octavo/internal/markdown"
)

//go:embed home.html
var homeHTML string

var homeTemplate = template.Must(template.New("home").Parse(homeHTML))

type homePageData struct {
	SiteTitle   string
	PageTitle   string
	Description string
	Theme       string
	StyleName   string
	ThemeCSS    template.CSS
	FontFaces   template.CSS
	Stylesheets []string
	Nav         []NavItem
	LiveReload  bool
	Body        template.HTML
	RecentPosts []Post
	HasBlog     bool
	Books       []card
	HasMore     bool
}

// writeHome renders home.md as public/index.html with optional recent posts and books.
func (l *Library) writeHome(public string, posts []Post, th *Theme, liveReload, drafts bool) (bool, error) {
	if err := writeFonts(filepath.Join(public, "assets", "fonts")); err != nil {
		return false, err
	}
	raw, err := os.ReadFile(l.HomeFile())
	if err != nil {
		return false, err
	}
	doc, err := markdown.Parse(raw)
	if err != nil {
		return false, err
	}
	var bodyBuf bytes.Buffer
	if err := doc.Render(&bodyBuf, markdown.RenderOptions{Format: "html"}); err != nil {
		return false, err
	}

	pageTitle := strings.TrimSpace(doc.Title)
	if pageTitle == "" {
		pageTitle = l.Config.Library.Title
	}

	var recent []Post
	if limit := l.Config.Home.RecentPosts; limit > 0 && len(posts) > 0 {
		if len(posts) > limit {
			recent = posts[:limit]
		} else {
			recent = posts
		}
	}

	allCards := l.buildBookCards(public, "", drafts)
	shownCards := allCards
	if len(l.Config.Home.FeaturedBooks) > 0 {
		want := map[string]bool{}
		for _, name := range l.Config.Home.FeaturedBooks {
			want[strings.ToLower(name)] = true
		}
		shownCards = nil
		for _, c := range allCards {
			if want[strings.ToLower(c.Name)] {
				shownCards = append(shownCards, c)
			}
		}
	}

	styles, err := l.copyStylesheets(public, "")
	if err != nil {
		return false, err
	}

	data := homePageData{
		SiteTitle:   l.Config.Library.Title,
		PageTitle:   pageTitle,
		Description: l.Config.Library.Description,
		Theme:       l.Config.Library.Theme,
		StyleName:   th.Name,
		ThemeCSS:    th.CSS,
		FontFaces:   template.CSS(fonts.CSS("assets/fonts/", titleFont)),
		Stylesheets: styles,
		Nav:         l.siteNav("", "home"),
		LiveReload:  liveReload,
		Body:        template.HTML(bodyBuf.String()),
		RecentPosts: recent,
		HasBlog:     l.HasBlog(),
		Books:       shownCards,
		HasMore:     len(allCards) > 0,
	}

	var out bytes.Buffer
	if err := th.Home.Execute(&out, data); err != nil {
		return false, err
	}
	file := filepath.Join(public, "index.html")
	if old, err := os.ReadFile(file); err == nil && bytes.Equal(old, out.Bytes()) {
		return false, nil
	}
	return true, fsutil.WriteFile(file, out.Bytes())
}
