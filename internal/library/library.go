// Package library handles a folder of several books. Each book builds into
// its own output folder, then is copied into one public folder that also
// holds a portal page listing every book.
//
//	my-library/
//	├── octavo-library.yml
//	├── books/
//	│   ├── Linux/      a normal book: octavo.yml, chapters, _book/
//	│   └── Go/
//	└── public/         the site to host
//	    ├── index.html  the portal
//	    └── html/Linux/, html/Go/
package library

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/kanthi/octavo/internal/book"
	"github.com/kanthi/octavo/internal/config"
	"github.com/kanthi/octavo/internal/format"
	"github.com/kanthi/octavo/internal/format/html"
	"github.com/kanthi/octavo/internal/fsutil"
	"github.com/kanthi/octavo/internal/progress"
	"github.com/kanthi/octavo/internal/versions"
)

// FileName marks a folder as a library.
const FileName = "octavo-library.yml"

type Config struct {
	Library Settings             `yaml:"library"`
	Home    HomeSettings         `yaml:"home"`
	Blog    BlogSettings         `yaml:"blog"`
	Publish map[string]yaml.Node `yaml:"publish"`
}

type HomeSettings struct {
	File          string   `yaml:"file"`           // default: home.md
	RecentPosts   int      `yaml:"recent-posts"`   // default: 5 (0 hides recent posts)
	FeaturedBooks []string `yaml:"featured-books"` // optional subset of book folder names
}

type BlogSettings struct {
	Dir         string `yaml:"dir"`         // default: blog
	Title       string `yaml:"title"`       // default: Blog
	Description string `yaml:"description"` // optional subtitle on /blog/
}

type Settings struct {
	Title       string            `yaml:"title"`
	Description string            `yaml:"description"`
	BooksDir    string            `yaml:"books-dir"`  // folder holding one subfolder per book
	OutputDir   string            `yaml:"output-dir"` // the public folder
	Theme       string            `yaml:"theme"`      // light, dark or auto
	Style       string            `yaml:"style"`      // visual theme preset (default, minimal, editorial, terminal) or path to a theme folder
	SiteURL     string            `yaml:"site-url"`   // the site's address, for the sitemap and link previews
	CSS         config.StringList `yaml:"css"`        // your stylesheets for the portal page
}

type Library struct {
	Dir    string // absolute path of the library folder
	Config *Config
	Books  []string // book folder names, in alphabetical order
	drafts map[string]bool
	mu     sync.Mutex           // guards facts, while books build in parallel
	facts  map[string]bookFacts // book -> what its portal card shows, for books loaded in this run
}

// bookFacts is what a portal card says about a book that comes from its
// chapters rather than its octavo.yml.
type bookFacts struct {
	chapters int    // every chapter, including those added by number
	updated  string // YYYY-MM-DD, the newest chapter date
}

func (l *Library) setFacts(name string, b *book.Book) {
	l.mu.Lock()
	l.facts[name] = bookFacts{chapters: len(b.Chapters), updated: b.Updated}
	l.mu.Unlock()
}

// Is reports whether dir is a library folder.
func Is(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, FileName))
	return err == nil
}

// Load reads octavo-library.yml and finds the books, home page, or blog.
// A library with no books, no home page, and no blog is an error; use Open
// where an empty library is fine.
func Load(dir string) (*Library, error) {
	l, err := Open(dir)
	if err != nil {
		return nil, err
	}
	if len(l.Books) == 0 && !l.HasHome() && !l.HasBlog() {
		return nil, fmt.Errorf("no books in %s yet; add one with \"octavo add <Name>\"", l.rel(l.BooksDir()))
	}
	return l, nil
}

// Open reads octavo-library.yml and finds the books, if there are any.
func Open(dir string) (*Library, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	file := filepath.Join(abs, FileName)
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	c := Config{
		Library: Settings{Title: "Books", BooksDir: "books", OutputDir: "public", Theme: "auto"},
		Home:    HomeSettings{File: "home.md", RecentPosts: 5},
		Blog:    BlogSettings{Dir: "blog", Title: "Blog"},
	}
	if err := yaml.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if c.Home.File == "" {
		c.Home.File = "home.md"
	}
	if c.Blog.Dir == "" {
		c.Blog.Dir = "blog"
	}
	if c.Blog.Title == "" {
		c.Blog.Title = "Blog"
	}
	if u := os.Getenv("OCTAVO_SITE_URL"); u != "" {
		c.Library.SiteURL = u
	}
	switch c.Library.Theme {
	case "light", "dark", "auto":
	default:
		return nil, fmt.Errorf("%s: theme must be light, dark or auto, not %q", file, c.Library.Theme)
	}
	if err := config.CheckOutputDir(abs, c.Library.OutputDir); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	l := &Library{Dir: abs, Config: &c, drafts: map[string]bool{}, facts: map[string]bookFacts{}}
	entries, err := os.ReadDir(l.BooksDir())
	if err != nil {
		if !os.IsNotExist(err) || (!l.HasHome() && !l.HasBlog()) {
			return nil, fmt.Errorf("books folder: %w", err)
		}
	}
	for _, e := range entries {
		bookDir := filepath.Join(l.BooksDir(), e.Name())
		if _, err := os.Stat(filepath.Join(bookDir, config.FileName)); err == nil && e.IsDir() {
			l.Books = append(l.Books, e.Name())
			// A book whose settings do not load is not a draft; building it
			// reports the error.
			if cfg, err := config.Load(bookDir); err == nil && cfg.Book.Draft {
				l.drafts[e.Name()] = true
			}
		}
	}
	sort.Strings(l.Books)
	return l, nil
}

// Draft reports whether a book is marked "draft: true" in its octavo.yml.
func (l *Library) Draft(name string) bool { return l.drafts[name] }

// Find returns the folder name of a book, matched in any letter case.
func (l *Library) Find(name string) (string, bool) {
	for _, have := range l.Books {
		if strings.EqualFold(have, name) {
			return have, true
		}
	}
	return "", false
}

func (l *Library) BooksDir() string  { return l.abs(l.Config.Library.BooksDir) }
func (l *Library) PublicDir() string { return l.abs(l.Config.Library.OutputDir) }
func (l *Library) HomeFile() string  { return l.abs(l.Config.Home.File) }
func (l *Library) BlogDir() string   { return l.abs(l.Config.Blog.Dir) }

// HasHome reports whether the library has a home.md landing page.
func (l *Library) HasHome() bool {
	info, err := os.Stat(l.HomeFile())
	return err == nil && !info.IsDir()
}

// HasBlog reports whether the library has a blog/ folder.
func (l *Library) HasBlog() bool {
	info, err := os.Stat(l.BlogDir())
	return err == nil && info.IsDir()
}

func (l *Library) abs(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(l.Dir, p)
}

// BuildOptions control one build of the library.
type BuildOptions struct {
	Only       []string  // book names to build; empty means every book
	Drafts     bool      // also build books marked "draft: true"; without it they are skipped
	Formats    []string  // formats to build; empty means the ones each book enables
	PublicDir  string    // overrides the library's public folder (used by preview)
	Direct     bool      // build straight into the public folder, leaving each book's own output folder alone
	LiveReload bool      // preview mode
	Log        io.Writer         // progress and warnings
	Progress   progress.Reporter // optional live progress reporter
	Jobs       int               // books built at the same time; 0 means a sensible default

	// State, used with Direct, makes builds incremental: keep one State
	// between builds and each build only redoes the files that changed.
	State *State
}

// State is what a library remembers between incremental builds.
type State struct {
	mu      sync.Mutex // guards books, while books build in parallel
	started bool
	books   map[string]*bookState
}

type bookState struct {
	out   *format.Output
	cache *book.Cache
}

func NewState() *State { return &State{books: map[string]*bookState{}} }

// BookResult summarizes one book in a library build.
type BookResult struct {
	Name     string
	Chapters int
	Added    int
	Formats  []string
	Duration time.Duration
	Draft    bool
	Err      error
}

// Result says what a build did.
type Result struct {
	Built      []string
	Failed     []string
	Drafts     []string // draft books left out of this build
	Posts      int      // blog posts built
	DraftPosts int      // draft blog posts skipped
	HasHome    bool
	HasBlog    bool
	Public     string
	Changed    []string // files written in the public folder, relative to it (Direct builds only)
	Books      []BookResult
	Duration   time.Duration
}

// Build renders books and refreshes the portal. A full build empties the
// public folder first. Building selected books replaces only their copies and
// keeps the other books that are already in the public folder. A book that
// fails does not stop the others; Build then returns an error at the end.
func (l *Library) Build(opts BuildOptions) (Result, error) {
	if opts.Log == nil {
		opts.Log = io.Discard
	}
	public := l.PublicDir()
	if opts.PublicDir != "" {
		public = opts.PublicDir
	}
	buildStart := time.Now()
	res := Result{Public: public}

	var names []string
	if len(opts.Only) > 0 {
		for _, want := range opts.Only {
			found, ok := l.Find(want)
			if !ok {
				return res, fmt.Errorf("no book %q in this library (books: %s)", want, strings.Join(l.Books, ", "))
			}
			if l.Draft(found) && !opts.Drafts {
				return res, fmt.Errorf("%s is a draft (draft: true in its %s); add --drafts to build it", found, config.FileName)
			}
			if !slices.Contains(names, found) {
				names = append(names, found)
			}
		}
	} else {
		for _, name := range l.Books {
			if l.Draft(name) && !opts.Drafts {
				res.Drafts = append(res.Drafts, name)
				res.Books = append(res.Books, BookResult{Name: name, Draft: true})
				fmt.Fprintf(opts.Log, "  %-16s skipped: draft (add --drafts to build it)\n", name)
				continue
			}
			names = append(names, name)
		}
		if len(names) == 0 && !l.HasHome() && !l.HasBlog() {
			return res, fmt.Errorf("nothing to build: every book is a draft (%s); add --drafts to build them", strings.Join(res.Drafts, ", "))
		}
	}

	switch {
	case len(opts.Only) > 0:
		// Selected books only: the other books' copies stay.
	case opts.State != nil && opts.State.started:
		// An incremental build: drop books that left the library or became drafts.
		for name := range opts.State.books {
			if !slices.Contains(names, name) {
				delete(opts.State.books, name)
				if err := os.RemoveAll(filepath.Join(public, "html", name)); err != nil {
					return res, err
				}
			}
		}
	case !format.Partial(opts.Formats):
		// The public folder is emptied, so it must not hold the library itself,
		// the home folder, or the root of the disk.
		if err := config.CheckOutputDir(l.Dir, public); err != nil {
			return res, err
		}
		if err := fsutil.EmptyDir(public); err != nil {
			return res, err
		}
	}

	// Without --drafts, no copy of a draft may stay in the public folder, where
	// "octavo publish --no-render" would send it.
	if !opts.Drafts {
		for _, name := range l.Books {
			if l.Draft(name) {
				if err := removeCopies(public, name); err != nil {
					return res, err
				}
			}
		}
	}

	if opts.State != nil {
		opts.State.started = true
	}

	// Books are independent, so several build at once: a PDF waits on the
	// browser, and the browser uses its own processes. Each book writes its
	// messages to its own buffer; they are shown in the books' order as soon
	// as every book before them has finished.
	type outcome struct {
		log     bytes.Buffer
		changed []string
		info    BookResult
		err     error
	}
	results := make([]*outcome, len(names))
	done := make(chan int)
	jobs := opts.Jobs
	if jobs <= 0 {
		jobs = DefaultJobs()
	}
	rep := progress.OrNop(opts.Progress)
	rep.SetTotal(len(names))
	slots := make(chan struct{}, jobs)
	for i, name := range names {
		results[i] = &outcome{}
		go func() {
			slots <- struct{}{}
			defer func() { <-slots; done <- i }()
			rep.Start(name, name)
			rep.Update(name, "loading")
			bookStart := time.Now()
			o := results[i]
			bookOpts := opts
			bookOpts.Log = &o.log
			o.changed, o.info, o.err = l.buildBook(name, public, bookOpts)
			o.info.Name = name
			o.info.Duration = time.Since(bookStart)
			o.info.Err = o.err
			if o.err != nil {
				rep.Fail(name, o.err)
			} else {
				rep.Done(name)
			}
		}()
	}
	finished, next := make([]bool, len(names)), 0
	for range names {
		finished[<-done] = true
		for ; next < len(names) && finished[next]; next++ {
			name, o := names[next], results[next]
			opts.Log.Write(o.log.Bytes())
			for _, rel := range o.changed {
				res.Changed = append(res.Changed, "html/"+name+"/"+rel)
			}
			res.Books = append(res.Books, o.info)
			if o.err != nil {
				fmt.Fprintf(opts.Log, "  %-16s FAILED: %v\n", name, o.err)
				res.Failed = append(res.Failed, name)
				continue
			}
			res.Built = append(res.Built, name)
		}
	}
	res.HasHome = l.HasHome()
	res.HasBlog = l.HasBlog()

	th, err := l.loadTheme()
	if err != nil {
		return res, err
	}
	if err := th.copyAssets(public); err != nil {
		return res, err
	}

	var posts []Post
	if l.HasBlog() {
		rep.SetStatus("blog")
		var draftPosts int
		posts, draftPosts, err = l.LoadPosts(opts.Drafts)
		if err != nil {
			return res, fmt.Errorf("blog: %w", err)
		}
		res.Posts = len(posts)
		res.DraftPosts = draftPosts
		blogChanged, err := l.writeBlog(public, posts, th, opts.LiveReload)
		if err != nil {
			return res, fmt.Errorf("blog: %w", err)
		}
		res.Changed = append(res.Changed, blogChanged...)
	}

	rep.SetStatus("portal & sitemap")
	if len(l.Books) > 0 {
		portalChanged, portalRel, err := l.writePortal(public, th, opts.LiveReload, opts.Drafts)
		if err != nil {
			return res, err
		}
		if portalChanged {
			res.Changed = append(res.Changed, portalRel)
		}
	}
	if l.HasHome() {
		homeChanged, err := l.writeHome(public, posts, th, opts.LiveReload, opts.Drafts)
		if err != nil {
			return res, fmt.Errorf("home: %w", err)
		}
		if homeChanged {
			res.Changed = append(res.Changed, "index.html")
		}
	} else if len(l.Books) == 0 && l.HasBlog() {
		// Blog-only site without home.md: redirect / to /blog/index.html.
		redir := []byte("<!doctype html><meta charset=\"utf-8\"><meta http-equiv=\"refresh\" content=\"0; url=blog/index.html\"><title>Redirecting</title><p><a href=\"blog/index.html\">Continue to blog</a></p>\n")
		file := filepath.Join(public, "index.html")
		if old, err := os.ReadFile(file); err != nil || !bytes.Equal(old, redir) {
			if err := fsutil.WriteFile(file, redir); err != nil {
				return res, err
			}
			res.Changed = append(res.Changed, "index.html")
		}
	}
	extras, err := l.writeSiteFiles(public)
	if err != nil {
		return res, err
	}
	res.Changed = append(res.Changed, extras...)
	sort.Slice(res.Books, func(i, j int) bool { return res.Books[i].Name < res.Books[j].Name })
	res.Duration = time.Since(buildStart)
	if len(res.Failed) > 0 {
		return res, fmt.Errorf("%d of %d books failed: %s", len(res.Failed), len(names), strings.Join(res.Failed, ", "))
	}
	return res, nil
}

// DefaultJobs is how many books build at once unless told otherwise: one
// per two processor cores, at least 1 and at most 4. Each PDF runs a browser,
// which is heavy on memory, so more rarely helps.
func DefaultJobs() int {
	return min(max(runtime.NumCPU()/2, 1), 4)
}

// buildBook renders one book and returns the files it wrote, for Direct builds.
func (l *Library) buildBook(name, public string, opts BuildOptions) ([]string, BookResult, error) {
	site := filepath.Join(public, "html", name)
	siteURL := ""
	if u := l.Config.Library.SiteURL; u != "" {
		siteURL = strings.TrimSuffix(u, "/") + "/html/" + name + "/"
	}
	renderOpts := format.Options{
		LiveReload: opts.LiveReload, Log: opts.Log, Formats: opts.Formats,
		Progress: opts.Progress, ProgressID: name,
		InSite: true, SiteURL: siteURL,
		// Books sit two folders below the portal: html/<Name>/.
		HomeURL: "../../index.html", HomeLabel: l.Config.Library.Title,
		// The PDF and EPUB are moved to public/pdf and public/epub (see below).
		DownloadURL: func(kind, _ string) string { return "../../" + kind + "/" + name + "." + kind },
	}
	bookDir := filepath.Join(l.BooksDir(), name)

	if opts.Direct {
		st := &bookState{out: format.NewOutput(site), cache: book.NewCache()}
		if opts.State != nil {
			opts.State.mu.Lock()
			if old, ok := opts.State.books[name]; ok {
				st = old
			}
			opts.State.books[name] = st
			opts.State.mu.Unlock()
		}
		b, err := book.LoadCached(bookDir, st.cache)
		if err != nil {
			return nil, BookResult{Name: name}, err
		}
		l.setFacts(name, b)
		err = format.RenderAll(b, st.out, renderOpts)
		return st.out.Changed(), BookResult{Name: name, Chapters: len(b.Chapters), Added: len(b.Added)}, err
	}

	b, err := book.Load(bookDir)
	if err != nil {
		return nil, BookResult{Name: name}, err
	}
	l.setFacts(name, b)
	info := BookResult{Name: name, Chapters: len(b.Chapters), Added: len(b.Added)}
	out := b.OutputDir()
	if _, err := versions.Build(b, out, renderOpts); err != nil {
		return nil, info, err
	}
	if err := fsutil.EmptyDir(site); err != nil {
		return nil, info, err
	}
	if _, err := fsutil.CopyTree(out, site); err != nil {
		return nil, info, err
	}
	if _, err := os.Stat(filepath.Join(site, versions.Latest(b), "index.html")); err == nil {
		info.Formats = append(info.Formats, "html")
	}
	// The book files move out of the website copy into public/pdf and
	// public/epub, named after the book's folder.
	extras := ""
	for _, kind := range Downloads {
		target := filepath.Join(public, kind, name+"."+kind)
		if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
			return nil, info, err
		}
		var src string
		if file := format.OutputFile(b, kind); file != "" {
			cand := filepath.Join(site, versions.Latest(b), file)
			if _, err := os.Stat(cand); err == nil {
				src = cand
			}
		}
		if src == "" {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return nil, info, err
		}
		if err := os.Rename(src, target); err != nil {
			return nil, info, err
		}
		info.Formats = append(info.Formats, kind)
		extras += " + " + l.rel(target)
	}
	fmt.Fprintf(opts.Log, "  %-16s %d chapters  %s -> %s%s\n", name, len(b.Chapters), l.rel(out), l.rel(site), extras)
	if n := len(b.Added); n > 0 {
		fmt.Fprintf(opts.Log, "  %-16s + %d not in octavo.yml, added by number\n", "", n)
	}
	return nil, info, nil
}

// writeSiteFiles writes the site-wide 404 page, and the sitemap of every
// book's pages when the site's address is known. It returns the files it
// changed, relative to the public folder.
func (l *Library) writeSiteFiles(public string) ([]string, error) {
	files := map[string][]byte{"404.html": html.NotFound(l.Config.Library.Title, l.Config.Library.SiteURL)}
	if u := l.Config.Library.SiteURL; u != "" {
		u = strings.TrimSuffix(u, "/") + "/"
		pages := []string{"index.html"}
		for _, sub := range []string{"books", "blog", "html"} {
			err := filepath.WalkDir(filepath.Join(public, sub), func(p string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if !d.IsDir() && filepath.Ext(p) == ".html" && d.Name() != "404.html" && !html.IsRedirect(p) {
					rel, _ := filepath.Rel(public, p)
					pages = append(pages, filepath.ToSlash(rel))
				}
				return nil
			})
			if err != nil && !os.IsNotExist(err) {
				return nil, err
			}
		}
		files["sitemap.xml"] = html.Sitemap(u, pages)
	}
	var changed []string
	for name, data := range files {
		file := filepath.Join(public, name)
		if old, err := os.ReadFile(file); err == nil && bytes.Equal(old, data) {
			continue
		}
		if err := fsutil.WriteFile(file, data); err != nil {
			return nil, err
		}
		changed = append(changed, name)
	}
	sort.Strings(changed)
	return changed, nil
}

// removeCopies deletes a book's website, PDF and EPUB from the public folder.
func removeCopies(public, name string) error {
	if err := os.RemoveAll(filepath.Join(public, "html", name)); err != nil {
		return err
	}
	for _, kind := range Downloads {
		if err := os.Remove(filepath.Join(public, kind, name+"."+kind)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// Downloads are the single-file formats. A library keeps them beside the
// website copies, as public/<kind>/<Book>.<kind>.
var Downloads = []string{"pdf", "epub"}

// Rel shortens a path for messages: relative to the library when inside it.
func (l *Library) Rel(p string) string { return l.rel(p) }

// rel shortens a path for messages.
func (l *Library) rel(p string) string {
	if r, err := filepath.Rel(l.Dir, p); err == nil && filepath.IsLocal(r) {
		return r
	}
	return p
}
