package library

import (
	"bytes"
	_ "embed"
	"encoding/xml"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/kanthi/octavo/internal/format/fonts"
	"github.com/kanthi/octavo/internal/fsutil"
	"github.com/kanthi/octavo/internal/markdown"
)

//go:embed blog.html
var blogHTML string

var blogTemplates = template.Must(template.New("blog").Parse(blogHTML))

// Post is one parsed blog post.
type Post struct {
	Title       string
	Slug        string
	Date        time.Time
	DateStr     string
	Tags        []string
	Summary     string
	Draft       bool
	ReadingMins int
	Body        template.HTML
	PlainText   string
	SourcePath  string
	BundleDir   string // non-empty for folder/index.md leaf bundles
	Search      string
	Prev        *PostLink
	Next        *PostLink
}

// PostLink is a minimal link to an adjacent post.
type PostLink struct {
	Title string
	Slug  string
}

type postFrontMatter struct {
	Title   string   `yaml:"title"`
	Date    string   `yaml:"date"`
	Tags    []string `yaml:"tags"`
	Summary string   `yaml:"summary"`
	Draft   bool     `yaml:"draft"`
	Slug    string   `yaml:"slug"`
}

// NavItem is one link in the shared site navigation bar.
type NavItem struct {
	Label  string
	URL    string
	Active bool
}

var datePrefixRe = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})-(.+)$`)

// LoadPosts discovers and parses all blog posts under blog/posts/ (or blog/ if
// blog/posts/ does not exist). Drafts are skipped unless includeDrafts is true;
// the second return value is the count of skipped draft posts.
func (l *Library) LoadPosts(includeDrafts bool) ([]Post, int, error) {
	postsDir := filepath.Join(l.BlogDir(), "posts")
	if info, err := os.Stat(postsDir); err != nil || !info.IsDir() {
		postsDir = l.BlogDir()
	}
	entries, err := os.ReadDir(postsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, 0, nil
		}
		return nil, 0, err
	}

	var posts []Post
	drafts := 0
	seenSlugs := map[string]string{}

	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			continue
		}
		var srcFile, bundleDir, baseName string
		if e.IsDir() {
			cand := filepath.Join(postsDir, name, "index.md")
			if _, err := os.Stat(cand); err != nil {
				continue
			}
			srcFile = cand
			bundleDir = filepath.Join(postsDir, name)
			baseName = name
		} else if strings.HasSuffix(strings.ToLower(name), ".md") {
			srcFile = filepath.Join(postsDir, name)
			baseName = strings.TrimSuffix(name, filepath.Ext(name))
		} else {
			continue
		}

		p, err := parsePost(srcFile, bundleDir, baseName)
		if err != nil {
			return nil, 0, fmt.Errorf("%s: %w", l.rel(srcFile), err)
		}
		if p.Draft && !includeDrafts {
			drafts++
			continue
		}
		if prev, exists := seenSlugs[p.Slug]; exists {
			return nil, 0, fmt.Errorf("duplicate blog slug %q (%s and %s)", p.Slug, l.rel(prev), l.rel(srcFile))
		}
		seenSlugs[p.Slug] = srcFile
		posts = append(posts, p)
	}

	sort.Slice(posts, func(i, j int) bool {
		if !posts[i].Date.Equal(posts[j].Date) {
			return posts[i].Date.After(posts[j].Date)
		}
		return posts[i].Slug < posts[j].Slug
	})

	for i := range posts {
		if i > 0 {
			posts[i].Next = &PostLink{Title: posts[i-1].Title, Slug: posts[i-1].Slug}
		}
		if i+1 < len(posts) {
			posts[i].Prev = &PostLink{Title: posts[i+1].Title, Slug: posts[i+1].Slug}
		}
	}

	return posts, drafts, nil
}

func parsePost(srcFile, bundleDir, baseName string) (Post, error) {
	raw, err := os.ReadFile(srcFile)
	if err != nil {
		return Post{}, err
	}
	front, _ := splitFrontMatterBytes(raw)
	var fm postFrontMatter
	if len(front) > 0 {
		if err := yaml.Unmarshal(front, &fm); err != nil {
			return Post{}, fmt.Errorf("front matter: %w", err)
		}
	}

	doc, err := markdown.Parse(raw)
	if err != nil {
		return Post{}, err
	}
	var bodyBuf bytes.Buffer
	if err := doc.Render(&bodyBuf, markdown.RenderOptions{Format: "html"}); err != nil {
		return Post{}, err
	}

	fileDate := ""
	slugBase := baseName
	if m := datePrefixRe.FindStringSubmatch(baseName); m != nil {
		fileDate = m[1]
		slugBase = m[2]
	}

	dateStr := strings.TrimSpace(fm.Date)
	if dateStr == "" {
		dateStr = fileDate
	}
	var parsedDate time.Time
	if dateStr != "" {
		if t, err := time.Parse("2006-01-02", dateStr); err == nil {
			parsedDate = t
			dateStr = t.Format("2006-01-02")
		} else if t, err := time.Parse(time.RFC3339, dateStr); err == nil {
			parsedDate = t
			dateStr = t.Format("2006-01-02")
		} else {
			return Post{}, fmt.Errorf("invalid date %q (expected YYYY-MM-DD)", dateStr)
		}
	}

	title := strings.TrimSpace(fm.Title)
	if title == "" {
		title = strings.TrimSpace(doc.Title)
	}
	if title == "" {
		title = strings.ReplaceAll(slugBase, "-", " ")
	}

	slug := Slugify(fm.Slug)
	if slug == "" {
		slug = Slugify(slugBase)
	}

	var tags []string
	seenTag := map[string]bool{}
	for _, t := range fm.Tags {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		key := strings.ToLower(t)
		if !seenTag[key] {
			seenTag[key] = true
			tags = append(tags, t)
		}
	}

	plain := doc.PlainText()
	summary := strings.TrimSpace(fm.Summary)
	if summary == "" && plain != "" {
		summary = excerpt(plain, 180)
	}

	words := len(strings.Fields(plain))
	mins := (words + 199) / 200
	if mins < 1 {
		mins = 1
	}

	search := strings.ToLower(strings.Join(append([]string{title, summary, strings.Join(tags, " ")}, dateStr), " "))

	return Post{
		Title:       title,
		Slug:        slug,
		Date:        parsedDate,
		DateStr:     dateStr,
		Tags:        tags,
		Summary:     summary,
		Draft:       fm.Draft,
		ReadingMins: mins,
		Body:        template.HTML(bodyBuf.String()),
		PlainText:   plain,
		SourcePath:  srcFile,
		BundleDir:   bundleDir,
		Search:      search,
	}, nil
}

// Slugify converts a string into a URL-safe lowercase slug.
func Slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevDash = false
		case r == '-' || r == '_' || r == ' ' || r == '/':
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

func excerpt(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= max {
		return s
	}
	cut := strings.LastIndex(s[:max], " ")
	if cut < max/2 {
		cut = max
	}
	return strings.TrimRight(s[:cut], ".,;:") + "…"
}

func splitFrontMatterBytes(src []byte) (front, body []byte) {
	if !bytes.HasPrefix(src, []byte("---\n")) && !bytes.HasPrefix(src, []byte("---\r\n")) {
		return nil, src
	}
	rest := src[4:]
	if bytes.HasPrefix(src, []byte("---\r\n")) {
		rest = src[5:]
	}
	idx := bytes.Index(rest, []byte("\n---"))
	if idx < 0 {
		return nil, src
	}
	front = rest[:idx]
	after := rest[idx+4:]
	if bytes.HasPrefix(after, []byte("\r\n")) {
		after = after[2:]
	} else if bytes.HasPrefix(after, []byte("\n")) {
		after = after[1:]
	}
	return front, after
}

type blogPageData struct {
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
	RootPrefix  string // e.g. "../" from /blog/, "../../" from /blog/<slug>/
	Kind        string // "list", "post", "tag"
	ActiveTag   string
	Tags        []tagCount
	Posts       []Post
	Post        Post
}

type tagCount struct {
	Name  string
	Slug  string
	Count int
}

// siteNav builds the shared top navigation bar relative to rootPrefix (e.g. "", "../", "../../").
func (l *Library) siteNav(rootPrefix, active string) []NavItem {
	hasHome := l.HasHome()
	hasBlog := l.HasBlog()
	hasBooks := len(l.Books) > 0
	if !hasHome && !hasBlog {
		return nil
	}
	var items []NavItem
	if hasHome {
		items = append(items, NavItem{Label: "Home", URL: rootPrefix + "index.html", Active: active == "home"})
	}
	if hasBlog {
		items = append(items, NavItem{Label: l.Config.Blog.Title, URL: rootPrefix + "blog/index.html", Active: active == "blog"})
	}
	if hasBooks {
		booksURL := rootPrefix + "index.html"
		if hasHome {
			booksURL = rootPrefix + "books/index.html"
		}
		items = append(items, NavItem{Label: "Books", URL: booksURL, Active: active == "books"})
	}
	return items
}

func (l *Library) copyStylesheets(public, rootPrefix string) ([]string, error) {
	var out []string
	for _, css := range l.Config.Library.CSS {
		rel := filepath.ToSlash(css)
		if !filepath.IsLocal(css) {
			continue
		}
		if err := fsutil.CopyFile(filepath.Join(l.Dir, css), filepath.Join(public, "assets", filepath.FromSlash(rel))); err != nil {
			return nil, err
		}
		out = append(out, rootPrefix+"assets/"+rel)
	}
	return out, nil
}

// writeBlog renders /blog/index.html, /blog/<slug>/index.html, /blog/tags/<tag>/index.html,
// /blog/rss.xml, and copies shared blog asset folders (like blog/images/) and post bundle
// asset folders (like blog/posts/<post>/img/).
func (l *Library) writeBlog(public string, posts []Post, th *Theme, liveReload bool) ([]string, error) {
	if err := writeFonts(filepath.Join(public, "assets", "fonts")); err != nil {
		return nil, err
	}
	blogOut := filepath.Join(public, "blog")
	if err := os.MkdirAll(blogOut, 0o755); err != nil {
		return nil, err
	}

	var changed []string

	// Copy shared asset subdirectories in blog/ (everything except posts/ and dotfiles).
	if entries, err := os.ReadDir(l.BlogDir()); err == nil {
		for _, e := range entries {
			name := e.Name()
			if name == "posts" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				continue
			}
			if e.IsDir() {
				src := filepath.Join(l.BlogDir(), name)
				dst := filepath.Join(blogOut, name)
				if _, err := fsutil.CopyTree(src, dst); err != nil {
					return nil, err
				}
			}
		}
	}

	// Collect tags.
	tagMap := map[string][]Post{}
	tagDisplay := map[string]string{}
	for _, p := range posts {
		for _, t := range p.Tags {
			slug := Slugify(t)
			if slug == "" {
				continue
			}
			tagMap[slug] = append(tagMap[slug], p)
			if _, ok := tagDisplay[slug]; !ok {
				tagDisplay[slug] = t
			}
		}
	}
	var allTags []tagCount
	for slug, list := range tagMap {
		allTags = append(allTags, tagCount{Name: tagDisplay[slug], Slug: slug, Count: len(list)})
	}
	sort.Slice(allTags, func(i, j int) bool {
		if allTags[i].Count != allTags[j].Count {
			return allTags[i].Count > allTags[j].Count
		}
		return allTags[i].Slug < allTags[j].Slug
	})

	// 1. /blog/index.html
	listCSS, err := l.copyStylesheets(public, "../")
	if err != nil {
		return nil, err
	}
	listData := blogPageData{
		SiteTitle:   l.Config.Library.Title,
		PageTitle:   l.Config.Blog.Title,
		Description: l.Config.Blog.Description,
		Theme:       l.Config.Library.Theme,
		StyleName:   th.Name,
		ThemeCSS:    th.CSS,
		FontFaces:   template.CSS(fonts.CSS("../assets/fonts/", titleFont)),
		Stylesheets: listCSS,
		Nav:         l.siteNav("../", "blog"),
		LiveReload:  liveReload,
		RootPrefix:  "../",
		Kind:        "list",
		Tags:        allTags,
		Posts:       posts,
	}
	if ok, err := writeTemplate(th.Blog, filepath.Join(blogOut, "index.html"), listData); err != nil {
		return nil, err
	} else if ok {
		changed = append(changed, "blog/index.html")
	}

	// 2. /blog/<slug>/index.html + bundle assets (e.g. img/)
	postCSS, err := l.copyStylesheets(public, "../../")
	if err != nil {
		return nil, err
	}
	for _, p := range posts {
		postDir := filepath.Join(blogOut, p.Slug)
		if p.BundleDir != "" {
			if err := copyBundleAssets(p.BundleDir, postDir); err != nil {
				return nil, err
			}
		}
		pd := blogPageData{
			SiteTitle:   l.Config.Library.Title,
			PageTitle:   p.Title,
			Description: p.Summary,
			Theme:       l.Config.Library.Theme,
			StyleName:   th.Name,
			ThemeCSS:    th.CSS,
			FontFaces:   template.CSS(fonts.CSS("../../assets/fonts/", titleFont)),
			Stylesheets: postCSS,
			Nav:         l.siteNav("../../", "blog"),
			LiveReload:  liveReload,
			RootPrefix:  "../../",
			Kind:        "post",
			Post:        p,
		}
		if ok, err := writeTemplate(th.Blog, filepath.Join(postDir, "index.html"), pd); err != nil {
			return nil, err
		} else if ok {
			changed = append(changed, "blog/"+p.Slug+"/index.html")
		}
	}

	// 3. /blog/tags/<tag>/index.html
	tagCSS, err := l.copyStylesheets(public, "../../../")
	if err != nil {
		return nil, err
	}
	for _, tc := range allTags {
		td := blogPageData{
			SiteTitle:   l.Config.Library.Title,
			PageTitle:   "#" + tc.Name + " · " + l.Config.Blog.Title,
			Description: fmt.Sprintf("Posts tagged %s", tc.Name),
			Theme:       l.Config.Library.Theme,
			StyleName:   th.Name,
			ThemeCSS:    th.CSS,
			FontFaces:   template.CSS(fonts.CSS("../../../assets/fonts/", titleFont)),
			Stylesheets: tagCSS,
			Nav:         l.siteNav("../../../", "blog"),
			LiveReload:  liveReload,
			RootPrefix:  "../../../",
			Kind:        "tag",
			ActiveTag:   tc.Name,
			Tags:        allTags,
			Posts:       tagMap[tc.Slug],
		}
		if ok, err := writeTemplate(th.Blog, filepath.Join(blogOut, "tags", tc.Slug, "index.html"), td); err != nil {
			return nil, err
		} else if ok {
			changed = append(changed, "blog/tags/"+tc.Slug+"/index.html")
		}
	}

	// 4. /blog/rss.xml
	rssBytes, err := l.renderRSS(posts)
	if err != nil {
		return nil, err
	}
	rssFile := filepath.Join(blogOut, "rss.xml")
	if old, err := os.ReadFile(rssFile); err != nil || !bytes.Equal(old, rssBytes) {
		if err := fsutil.WriteFile(rssFile, rssBytes); err != nil {
			return nil, err
		}
		changed = append(changed, "blog/rss.xml")
	}

	return changed, nil
}

func copyBundleAssets(srcDir, dstDir string) error {
	return filepath.WalkDir(srcDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil || rel == "." {
			return err
		}
		if !d.IsDir() && strings.EqualFold(rel, "index.md") {
			return nil
		}
		target := filepath.Join(dstDir, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return fsutil.CopyFile(p, target)
	})
}

func writeTemplate(tmpl *template.Template, file string, data blogPageData) (bool, error) {
	var out bytes.Buffer
	if err := tmpl.Execute(&out, data); err != nil {
		return false, err
	}
	if old, err := os.ReadFile(file); err == nil && bytes.Equal(old, out.Bytes()) {
		return false, nil
	}
	return true, fsutil.WriteFile(file, out.Bytes())
}

type rssDoc struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title       string    `xml:"title"`
	Link        string    `xml:"link"`
	Description string    `xml:"description"`
	Items       []rssItem `xml:"item"`
}

type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	PubDate     string `xml:"pubDate,omitempty"`
	GUID        string `xml:"guid"`
}

func (l *Library) renderRSS(posts []Post) ([]byte, error) {
	base := strings.TrimSuffix(l.Config.Library.SiteURL, "/")
	blogLink := base + "/blog/"
	if base == "" {
		blogLink = "/blog/"
	}
	ch := rssChannel{
		Title:       l.Config.Library.Title + " — " + l.Config.Blog.Title,
		Link:        blogLink,
		Description: l.Config.Blog.Description,
	}
	if ch.Description == "" {
		ch.Description = l.Config.Library.Description
	}
	for _, p := range posts {
		link := blogLink + p.Slug + "/"
		item := rssItem{
			Title:       p.Title,
			Link:        link,
			Description: p.Summary,
			GUID:        link,
		}
		if !p.Date.IsZero() {
			item.PubDate = p.Date.Format(time.RFC1123Z)
		}
		ch.Items = append(ch.Items, item)
	}
	raw, err := xml.MarshalIndent(rssDoc{Version: "2.0", Channel: ch}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), append(raw, '\n')...), nil
}
