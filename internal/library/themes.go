package library

import (
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"

	"github.com/kanthi/octavo/internal/fsutil"
)

// Theme holds the resolved visual theme for a library's Home, Blog, and Portal pages.
type Theme struct {
	Name   string             // preset name ("default", "minimal", "editorial", "terminal") or custom folder name
	CSS    template.CSS       // extra CSS injected after base styles
	Home   *template.Template // optional override for home.html
	Blog   *template.Template // optional override for blog.html
	Portal *template.Template // optional override for portal.html
	Dir    string             // non-empty when loaded from a local theme directory
}

var builtinThemes = map[string]string{
	"default": "",
	"minimal": `
:root {
  --bg: #ffffff; --surface: #ffffff; --text: #111111; --text-soft: #666666; --border: #eaeaea; --accent: #111111; --code-bg: #f5f5f5;
  --font-title: system-ui, -apple-system, "Segoe UI", Roboto, sans-serif;
}
[data-theme="dark"] {
  --bg: #0c0c0d; --surface: #111113; --text: #f3f3f4; --text-soft: #8e8e93; --border: #242428; --accent: #ffffff; --code-bg: #1a1a1e;
}
.topbar { border-bottom-style: solid; }
.post-card, .post-row, .card { border-radius: .35rem; box-shadow: none !important; }
.post-card:hover, .card:hover { transform: none; border-color: var(--text); }
.tag { border-radius: .25rem; }
`,
	"editorial": `
:root {
  --bg: #fbf8f1; --surface: #fffdf8; --text: #1f1a17; --text-soft: #6b5e54; --border: #e5dccb; --accent: #9e2a2b; --code-bg: #f2ece1;
  --font-ui: "Literata", Georgia, "Times New Roman", serif;
  --font-title: "Literata", Georgia, "Times New Roman", serif;
}
[data-theme="dark"] {
  --bg: #171412; --surface: #201c19; --text: #efe9df; --text-soft: #a6998c; --border: #342d28; --accent: #e07a5f; --code-bg: #29231f;
}
h1, h2 { letter-spacing: -.02em; }
.topbar { border-bottom: 2px solid var(--border); }
.post-card { border-radius: .4rem; border-left: 3px solid var(--accent); }
.post-row { border-radius: .4rem; }
article.prose > p:first-of-type::first-letter { font: 600 2.6rem/1 var(--font-title); float: left; padding: .15rem .45rem 0 0; color: var(--accent); }
`,
	"terminal": `
:root {
  --bg: #f4f6f8; --surface: #ffffff; --text: #0f172a; --text-soft: #475569; --border: #cbd5e1; --accent: #0f766e; --code-bg: #e2e8f0;
  --font-title: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
}
[data-theme="dark"] {
  --bg: #0b0f14; --surface: #111821; --text: #e2e8f0; --text-soft: #94a3b8; --border: #1e293b; --accent: #34d399; --code-bg: #16202c;
}
.topbar { font-family: var(--font-mono); }
.brand::before { content: "$ "; color: var(--accent); }
.post-card, .post-row, .card, .tag, #filter, .rss-link, #theme-toggle { border-radius: .2rem; }
.post-meta, .section-head a, .nav a { font-family: var(--font-mono); font-size: .84rem; }
`,
}

// BuiltinThemes returns the names of the built-in visual themes.
func BuiltinThemes() []string {
	return []string{"default", "minimal", "editorial", "terminal"}
}

// loadTheme resolves l.Config.Library.Style to a built-in preset or a custom theme directory.
func (l *Library) loadTheme() (*Theme, error) {
	style := strings.TrimSpace(l.Config.Library.Style)
	if style == "" {
		style = "default"
	}
	if css, ok := builtinThemes[strings.ToLower(style)]; ok {
		return &Theme{
			Name:   strings.ToLower(style),
			CSS:    template.CSS(css),
			Home:   homeTemplate,
			Blog:   blogTemplates,
			Portal: portalTemplate,
		}, nil
	}

	// Custom theme directory (relative to library root or absolute).
	dir := l.abs(style)
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("unknown style %q (use one of %s, or a path to a theme folder)", style, strings.Join(BuiltinThemes(), ", "))
	}

	th := &Theme{
		Name:   filepath.Base(dir),
		Home:   homeTemplate,
		Blog:   blogTemplates,
		Portal: portalTemplate,
		Dir:    dir,
	}
	if data, err := os.ReadFile(filepath.Join(dir, "theme.css")); err == nil {
		th.CSS = template.CSS(data)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "home.html")); err == nil {
		tmpl, err := template.New("home").Parse(string(data))
		if err != nil {
			return nil, fmt.Errorf("theme %s/home.html: %w", style, err)
		}
		th.Home = tmpl
	}
	if data, err := os.ReadFile(filepath.Join(dir, "blog.html")); err == nil {
		tmpl, err := template.New("blog").Parse(string(data))
		if err != nil {
			return nil, fmt.Errorf("theme %s/blog.html: %w", style, err)
		}
		th.Blog = tmpl
	}
	if data, err := os.ReadFile(filepath.Join(dir, "portal.html")); err == nil {
		tmpl, err := template.New("portal").Parse(string(data))
		if err != nil {
			return nil, fmt.Errorf("theme %s/portal.html: %w", style, err)
		}
		th.Portal = tmpl
	}
	return th, nil
}

// copyAssets copies an optional assets/ folder from a custom theme into public/assets/theme/.
func (th *Theme) copyAssets(public string) error {
	if th == nil || th.Dir == "" {
		return nil
	}
	src := filepath.Join(th.Dir, "assets")
	if info, err := os.Stat(src); err != nil || !info.IsDir() {
		return nil
	}
	_, err := fsutil.CopyTree(src, filepath.Join(public, "assets", "theme"))
	return err
}
