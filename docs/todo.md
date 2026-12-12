# To-do

Gaps found on 2026-11-17 by comparing Octavo with Quarto, Pandoc, mdBook and GitBook. Ticked items are done; the rest are waiting for a decision or their turn. Updated 2026-11-25.

## Now (2026-11-17)

- [x] `octavo check`: broken links and `#` targets, missing images, chapter files not in the chapter list, unused images, images without alt text
- Quick wins
  - [x] Smart typography: curly quotes, dashes, ellipsis
  - [x] Heading links: a link icon beside each heading to copy its address
  - [x] ← and → keys for the previous and next chapter
  - [x] Favicon (`favicon:` setting, with a default)
  - [x] `sitemap.xml` (needs the site's address: `site-url:`)
  - [x] A 404 page
  - [x] Social preview cards (Open Graph and Twitter meta tags)
- Writing essentials
  - [x] Figures: an image alone in a paragraph becomes a numbered figure with a caption
  - [x] Image size: `{width=60%}` after an image
  - [x] Light and dark images: `name-dark.svg` beside `name.svg` is used on dark pages
  - [x] Includes: `{{< include file.md >}}`
  - [x] Variables: `{{< var name >}}`, set under `variables:` in `octavo.yml`
  - [x] Content for some formats only: `::: {.content-visible when-format="pdf"}`
  - [x] Dates: when the book was created and last updated, and "Last updated" on each chapter
- [ ] Document all of the above in `octavo guide`: later, once the feature set is final (decided 2026-11-17). Done so far: `octavo check` (reference), dates. Still missing: smart typography, heading links, figures, image size, light and dark images, includes, variables, format-only content, favicon, sitemap, 404, social cards.

## Later

### Getting Octavo to people
- [ ] Ready-made downloads for macOS, Linux and Windows (GoReleaser), and `brew install`
- [ ] Updates (planned 2026-11-20; a feature, so a minor version such as 0.2.0)
  - [ ] Update notice: at most once a day, in the background with a ~1.5 s timeout, ask for the newest version (the Go proxy's `@latest` now; GitHub Releases once there are downloads, with their release notes). One line after the command, such as "Octavo 0.1.3 is out (you have 0.1.2). Update: octavo update". A notice, never a question in the middle of `render` or `preview`. Quiet in CI, when output is not a terminal, for `dev` builds, in tests, and with `OCTAVO_NO_UPDATE_CHECK=1`. The guide says what is sent where (each check asks Google's Go proxy, or GitHub) and how to turn it off. The proxy lagged >10 minutes after v0.1.1, which a daily notice can live with.
  - [ ] `octavo update`, which first learns how Octavo was installed: a channel stamped at build time (`-ldflags -X …Channel=release|homebrew|scoop|go`), else the program's path (`/opt/homebrew/Cellar/…`, the Go bin folder)
    - `go install` copies: run `go install github.com/kanthi/octavo/cmd/octavo@vX.Y.Z`; warn when the running program is not the one in the Go bin folder, so no second copy is left behind
    - Homebrew, Scoop, winget, apt/rpm, Nix, Docker: never replace the file; print (or, after asking, run) that tool's upgrade command
    - Release downloads: replace itself. Download the file for this OS and CPU, check it against `checksums.txt` and a signature (cosign, or a minisign key built into Octavo) and refuse it if either fails, write it beside the program and rename it over (works while running on macOS and Linux; on Windows rename the running `.exe` to `octavo.old` and delete it next run); when the folder is not writable, say so and print the `sudo` command. `creativeprojects/go-selfupdate` covers most of this
  - [ ] Releases for it (with the GoReleaser item above): binaries for macOS, Linux and Windows on Intel and ARM, `checksums.txt`, signatures, a Homebrew tap and a Scoop bucket updated by GoReleaser. macOS: sign and notarize (Apple Developer ID, $99 a year) so downloads from a browser open without the "unidentified developer" warning
- [x] A `LICENSE` file: MIT, 2026-11-18
- [ ] Test on Windows: paths, preview, finding a browser
- [ ] Decide what of `AGENT_WORKLOG.md` belongs in a public repository

### Writing
- [ ] Maths: TeX (`$…$`, `$$…$$`) to MathML at build time, with a bundled math font
- [ ] Diagrams to SVG at build time: D2 built in, Mermaid through the headless browser, Graphviz when `dot` is installed; cached by content
- [ ] Cross-references: "Figure 3", "Table 2", "Section 4.1", numbered automatically
- [ ] Citations and a bibliography from BibTeX
- [ ] Code: line numbers, highlighted lines, a file-name title, code included from a source file
- [ ] Callouts: custom titles, callouts that fold
- [ ] Appendices numbered A, B, C; dedication and copyright pages
- [ ] Back-of-book index
- [ ] Animated SVG (asked 2026-11-18). Already works: inline `<svg>` with `<animate>` or CSS `@keyframes`, or `![](file.svg)`. It plays on the website and in some EPUB readers; the PDF shows the first frame. To do:
  - a guide section, "Animations and SVG": how to add one, what each format shows, and to draw a sensible first frame for the PDF
  - a `prefers-reduced-motion` rule in the built-in theme that stops animations for readers who turn motion off
  - tips: use `currentColor` so the SVG follows light and dark, and keep inline SVG valid XML for the EPUB
- [ ] Right-to-left languages
- [x] New chapters join by their number (`auto-add`), unnumbered ones reported; `octavo check` skips `_` names, 2026-11-18
- [ ] Chapter-level drafts
- [ ] Includes are expanded even inside inline code, so a chapter cannot show an include shortcode as an example. Needs an escape, or skipping code spans
- [ ] Heading ids the way Pandoc and Quarto make them (keep dots: `go-1.27`, not `go-127`), so links in imported books keep working. Found by `octavo check` on the imported Go book: 5 broken links.

### Website
- [x] Old addresses of moved chapters forward to the new place (`octavo-pages.txt`, `redirects:`), 2026-11-18
- [x] Versions side by side, from git refs, with a version menu (`versions:`), 2026-11-18
- [x] Offline reading: a service worker, and "Save for offline reading", 2026-11-18
- [ ] Installable PWA for books and the library portal (asked 2026-11-20): `manifest.webmanifest`, app icons (SVG + PNG with `apple-touch-icon` and mobile meta tags for iOS and Android), and a service worker on the portal page so either a single book or the whole library can be installed on mobile and desktop
- [ ] The whole book on one page (like mdBook's print page): Ctrl+F across the book, quick printing
- [ ] `llms.txt`, and the whole book as one Markdown file, for AI tools
- [ ] Tabs in chapters (macOS / Linux / Windows); the PDF and EPUB show every tab in turn
- [ ] Pop-up definitions for terms, and a glossary page made from the same list
- [ ] "Was this page helpful?", sent to an analytics tool the author chooses
- [ ] Share images drawn for each chapter (book title and chapter), for `og:image`
- [ ] Translations: one book in several languages, with a language menu
- [ ] "Edit this page" link
- [ ] Remember where the reader stopped; reading time
- [ ] Search: highlight matches on the page; test speed on a 1000-chapter book
- [ ] `head-html:` for analytics or comments (giscus)
- [ ] Portal order: a `books:` list in `octavo-library.yml`; `--skip` for one run
- [ ] Home page and blog sections for libraries (planned 2026-11-25, Hugo-style): optional `home:` (`home.md` landing page with recent posts and featured books, moving the books portal to `/books/` while keeping `/html/<Book>/` unchanged) and `blog:` (`blog/` posts as flat `.md` files or leaf bundles, front matter for date/tags/summary/draft/slug, tag archive pages, pagination, RSS feed, search, `octavo check` support, and post scaffolding)

### Output and speed
- [x] Build a library's books at the same time (`--jobs`): the three test books in every format went from 95 s to 53 s
- [x] Faster PDFs for big books: the Typst engine (`engine: auto|typst|chrome`), done 2026-11-17. All of mynotes: 41 s with Typst, 411 s with Chrome. Maybe bundle Typst later through WebAssembly (wazero)
- [ ] Smaller PDFs (about 28 KB per page now)
- [x] Page numbers on the PDF contents page (Typst engine)
- [ ] Word (`.docx`) output
- [ ] Incremental `octavo render` (only the preview is incremental now)
- [ ] Validate the EPUB with `epubcheck`; open it in Apple Books

### Workflow
- [ ] `octavo import` for Quarto books (the importer in `~/Workspace/RnD/octavo-test/tools/` is a start)
- [x] A GitHub Actions workflow file that publishes on every push: `octavo publish --setup github` (2026-11-18)
- [ ] Starter templates: `octavo new --template novel|technical|course`
- [ ] Build hooks: run a script before or after a build
- [ ] Test `ftp` against a real server, and `gh-pages` and the GitHub Actions workflow against GitHub (the workflow needs Octavo's repository to be public for `go install`)
- [ ] Preview addresses for pull requests (Netlify, Cloudflare Pages): each branch on its own address
- [ ] Free samples: publish some chapters as a sample beside the full book (as Leanpub does)

### Releases and distribution
- [ ] GoReleaser + GitHub Actions (`release.yml`): auto-build cross-platform binaries (`darwin`, `linux`, `windows`) and publish GitHub Releases on `v*` tags
- [ ] Inject version via `-ldflags` (`-X github.com/kanthi/octavo/internal/cli.Version={{.Version}}`) so `octavo version` always matches the git tag
- [ ] Homebrew tap (`kanthi/homebrew-tap`) updated automatically by GoReleaser (`brew install kanthi/tap/octavo`)
- [ ] CI workflow (`ci.yml`): run `go test ./...` and `go vet ./...` on every push and PR to `main`
- [ ] Shell completions (`octavo completion zsh|bash|fish`) and structured `--json` build summary output
- [ ] Unified library-wide search index and auto-generated `sitemap.xml` / RSS feed
