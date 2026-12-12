// Package ui renders compact, inline CLI progress using Bubble Tea (without
// alt-screen mode) when attached to an interactive terminal, and stays silent
// when writing to non-TTY buffers, pipes, or CI environments.
package ui

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/kanthi/octavo/internal/progress"
)

// IsInteractive reports whether w is an interactive terminal suitable for
// inline Bubble Tea rendering.
func IsInteractive(w io.Writer) bool {
	if os.Getenv("CI") != "" || os.Getenv("OCTAVO_PLAIN") != "" {
		return false
	}
	if term := strings.ToLower(strings.TrimSpace(os.Getenv("TERM"))); term == "dumb" {
		return false
	}
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}

// Session manages one inline Bubble Tea progress display and implements
// progress.Reporter. Always call Close when the operation finishes so transient
// lines are cleared before final output is printed.
type Session struct {
	active  bool
	program *tea.Program
	done    chan struct{}
	once    sync.Once
}

// Start begins an inline progress session writing to w (typically stderr).
// When plain is true or w is not an interactive terminal, Start returns an
// inactive Session whose methods are no-ops.
func Start(w io.Writer, title string, plain bool) *Session {
	if plain || !IsInteractive(w) {
		return &Session{}
	}
	m := newModel(title)
	p := tea.NewProgram(
		m,
		tea.WithOutput(w),
		tea.WithInput(nil),
		tea.WithoutSignalHandler(),
	)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = p.Run()
	}()
	return &Session{
		active:  true,
		program: p,
		done:    done,
	}
}

// Active reports whether the inline Bubble Tea renderer is running.
func (s *Session) Active() bool {
	return s != nil && s.active
}

// Close clears the transient inline progress block and waits for Bubble Tea to
// finish restoring the terminal. Safe to call multiple times.
func (s *Session) Close() {
	if s == nil || !s.active {
		return
	}
	s.once.Do(func() {
		s.program.Send(quitMsg{})
		<-s.done
	})
}

// WarnWriter returns an io.Writer that prints complete lines above the live
// Bubble Tea view when active, or returns fallback unchanged when inactive.
func (s *Session) WarnWriter(fallback io.Writer) io.Writer {
	if s == nil || !s.active {
		return fallback
	}
	return &lineWriter{program: s.program}
}

func (s *Session) SetTotal(n int) {
	if s.Active() {
		s.program.Send(setTotalMsg(n))
	}
}

func (s *Session) SetStatus(status string) {
	if s.Active() {
		s.program.Send(setStatusMsg(status))
	}
}

func (s *Session) Start(id, label string) {
	if s.Active() {
		s.program.Send(startMsg{id: id, label: label})
	}
}

func (s *Session) Update(id, stage string) {
	if s.Active() {
		s.program.Send(updateMsg{id: id, stage: stage})
	}
}

func (s *Session) Done(id string) {
	if s.Active() {
		s.program.Send(doneMsg{id: id})
	}
}

func (s *Session) Fail(id string, err error) {
	if s.Active() {
		s.program.Send(failMsg{id: id, err: err})
	}
}

var _ progress.Reporter = (*Session)(nil)

// LibraryBook holds one book's outcome for the interactive library summary.
type LibraryBook struct {
	Name     string
	Chapters int
	Added    int
	Formats  []string
	Duration time.Duration
	Draft    bool
	Err      error
}

// LibrarySummary holds the structured final summary of a library build.
type LibrarySummary struct {
	Title      string
	TotalBooks int
	Built      int
	Failed     int
	Drafts     int
	Posts      int
	DraftPosts int
	Duration   time.Duration
	Portal     string
	Books      []LibraryBook
}

// BookSummary holds the structured final summary of a single-book build.
type BookSummary struct {
	Title    string
	Chapters int
	Added    []string
	Versions int
	Latest   string
	Output   string
	Files    []OutputFile
	Duration time.Duration
}

// OutputFile is a single-file output (PDF, EPUB) shown in BookSummary.
type OutputFile struct {
	Kind string // "PDF", "EPUB"
	Path string
}

// PrintLibrarySummary writes a compact, pastel-styled library build summary.
func PrintLibrarySummary(w io.Writer, s LibrarySummary) {
	st := defaultStyles()

	totalChapters := 0
	nameWidth := 16
	for _, b := range s.Books {
		if !b.Draft && b.Err == nil {
			totalChapters += b.Chapters
		}
		if len(b.Name) > nameWidth {
			nameWidth = len(b.Name)
		}
	}

	for _, b := range s.Books {
		padded := fmt.Sprintf("%-*s", nameWidth, b.Name)
		switch {
		case b.Draft:
			fmt.Fprintf(w, "  %s %s  %s\n",
				st.warn.Render("○"),
				st.muted.Render(padded),
				st.warn.Render("draft (skipped)"),
			)
		case b.Err != nil:
			fmt.Fprintf(w, "  %s %s  %s\n",
				st.fail.Render("✗"),
				st.label.Render(padded),
				st.fail.Render(b.Err.Error()),
			)
		default:
			fmts := strings.Join(b.Formats, " · ")
			extra := ""
			if b.Added > 0 {
				extra = "  " + st.muted.Render(fmt.Sprintf("+%d auto-added", b.Added))
			}
			fmt.Fprintf(w, "  %s %s  %s  %s  %s%s\n",
				st.ok.Render("✓"),
				st.label.Render(padded),
				st.muted.Render(fmt.Sprintf("%4d ch", b.Chapters)),
				st.format.Render(fmt.Sprintf("%-18s", fmts)),
				st.muted.Render(fmt.Sprintf("%5s", formatDuration(b.Duration))),
				extra,
			)
		}
	}

	if s.Portal != "" {
		fmt.Fprintf(w, "  %s  %s\n", st.muted.Render("Portal"), st.path.Render(s.Portal))
	}

	if len(s.Books) > 0 || s.Portal != "" {
		fmt.Fprintln(w)
	}

	icon := st.ok.Bold(true).Render("✓")
	booksStyle := st.ok.Bold(true)
	if s.Failed > 0 {
		icon = st.fail.Bold(true).Render("✗")
		booksStyle = st.fail.Bold(true)
	}

	var meta []string
	if s.TotalBooks > 0 {
		meta = append(meta, booksStyle.Render(fmt.Sprintf("%d/%d books", s.Built, s.TotalBooks)))
	}
	if totalChapters > 0 {
		meta = append(meta, st.format.Bold(true).Render(fmt.Sprintf("%s chapters", formatInt(totalChapters))))
	}
	if s.Posts > 0 {
		noun := "posts"
		if s.Posts == 1 {
			noun = "post"
		}
		meta = append(meta, st.count.Bold(true).Render(fmt.Sprintf("%s %s", formatInt(s.Posts), noun)))
	}
	if s.Drafts > 0 {
		noun := "drafts"
		if s.Drafts == 1 {
			noun = "draft"
		}
		meta = append(meta, st.warn.Bold(true).Render(fmt.Sprintf("%d %s skipped", s.Drafts, noun)))
	}
	if s.DraftPosts > 0 {
		noun := "draft posts"
		if s.DraftPosts == 1 {
			noun = "draft post"
		}
		meta = append(meta, st.warn.Bold(true).Render(fmt.Sprintf("%d %s skipped", s.DraftPosts, noun)))
	}
	meta = append(meta, st.stage.Bold(true).Render(formatDuration(s.Duration)))

	sep := st.muted.Render(" · ")
	fmt.Fprintf(w, "%s %s  %s\n",
		icon,
		st.title.Render(fmt.Sprintf("Library %q", s.Title)),
		strings.Join(meta, sep),
	)
}

// PrintBookSummary writes a compact, pastel-styled single-book build summary.
func PrintBookSummary(w io.Writer, s BookSummary) {
	st := defaultStyles()

	meta := []string{
		fmt.Sprintf("%d chapters", s.Chapters),
		formatDuration(s.Duration),
	}
	if s.Versions > 0 {
		meta = append(meta, fmt.Sprintf("%d versions (latest: %s/)", s.Versions, s.Latest))
	}
	fmt.Fprintf(w, "%s %s  %s\n",
		st.ok.Render("✓"),
		st.title.Render(fmt.Sprintf("Built %q", s.Title)),
		st.muted.Render(strings.Join(meta, " · ")),
	)
	fmt.Fprintf(w, "  %s  %s\n", st.muted.Render("Output"), st.path.Render(s.Output))
	for _, f := range s.Files {
		fmt.Fprintf(w, "  %s  %s\n", st.format.Render(fmt.Sprintf("%-6s", f.Kind)), st.path.Render(f.Path))
	}
	if len(s.Added) > 0 {
		fmt.Fprintf(w, "  %s  %s\n",
			st.warn.Render("Added "),
			st.muted.Render(strings.Join(s.Added, ", ")),
		)
	}
}

type lineWriter struct {
	mu      sync.Mutex
	buf     bytes.Buffer
	program *tea.Program
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf.Write(p)
	for {
		data := w.buf.Bytes()
		idx := bytes.IndexByte(data, '\n')
		if idx < 0 {
			break
		}
		line := strings.TrimRight(string(data[:idx]), "\r")
		w.buf.Next(idx + 1)
		if line != "" {
			w.program.Printf("%s", line)
		}
	}
	return len(p), nil
}

type (
	setTotalMsg  int
	setStatusMsg string
	startMsg     struct{ id, label string }
	updateMsg    struct{ id, stage string }
	doneMsg      struct{ id string }
	failMsg      struct {
		id  string
		err error
	}
	quitMsg struct{}
)

type activeItem struct {
	label string
	stage string
}

type styles struct {
	spinner  lipgloss.Style
	title    lipgloss.Style
	count    lipgloss.Style
	barFill  lipgloss.Style
	barEmpty lipgloss.Style
	label    lipgloss.Style
	stage    lipgloss.Style
	format   lipgloss.Style
	ok       lipgloss.Style
	warn     lipgloss.Style
	fail     lipgloss.Style
	muted    lipgloss.Style
	path     lipgloss.Style
}

func defaultStyles() styles {
	lavender := lipgloss.AdaptiveColor{Light: "#7287FD", Dark: "#B4BEFE"}
	mint := lipgloss.AdaptiveColor{Light: "#179299", Dark: "#94E2D5"}
	sky := lipgloss.AdaptiveColor{Light: "#209FB5", Dark: "#89B4FA"}
	sage := lipgloss.AdaptiveColor{Light: "#40A02B", Dark: "#A6E3A1"}
	peach := lipgloss.AdaptiveColor{Light: "#DF8E1D", Dark: "#FAB387"}
	rose := lipgloss.AdaptiveColor{Light: "#D20F39", Dark: "#F38BA8"}
	muted := lipgloss.AdaptiveColor{Light: "#6C6F85", Dark: "#7F849C"}
	track := lipgloss.AdaptiveColor{Light: "#CCD0DA", Dark: "#45475A"}

	return styles{
		spinner:  lipgloss.NewStyle().Foreground(lavender),
		title:    lipgloss.NewStyle().Bold(true),
		count:    lipgloss.NewStyle().Foreground(lavender),
		barFill:  lipgloss.NewStyle().Foreground(lavender),
		barEmpty: lipgloss.NewStyle().Foreground(track),
		label:    lipgloss.NewStyle(),
		stage:    lipgloss.NewStyle().Foreground(mint),
		format:   lipgloss.NewStyle().Foreground(sky),
		ok:       lipgloss.NewStyle().Foreground(sage),
		warn:     lipgloss.NewStyle().Foreground(peach),
		fail:     lipgloss.NewStyle().Foreground(rose),
		muted:    lipgloss.NewStyle().Foreground(muted),
		path:     lipgloss.NewStyle().Foreground(muted),
	}
}

type model struct {
	title     string
	status    string
	spinner   spinner.Model
	styles    styles
	start     time.Time
	now       func() time.Time
	total     int
	completed int
	failed    int
	order     []string
	active    map[string]activeItem
	quitting  bool
}

func newModel(title string) model {
	st := defaultStyles()
	sp := spinner.New(
		spinner.WithSpinner(spinner.Dot),
		spinner.WithStyle(st.spinner),
	)
	return model{
		title:   title,
		spinner: sp,
		styles:  st,
		start:   time.Now(),
		now:     time.Now,
		active:  make(map[string]activeItem),
	}
}

func (m model) Init() tea.Cmd {
	return m.spinner.Tick
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case setTotalMsg:
		m.total = int(msg)
	case setStatusMsg:
		m.status = string(msg)
	case startMsg:
		if _, exists := m.active[msg.id]; !exists {
			m.order = append(m.order, msg.id)
		}
		m.active[msg.id] = activeItem{label: msg.label}
	case updateMsg:
		if item, exists := m.active[msg.id]; exists {
			item.stage = msg.stage
			m.active[msg.id] = item
		} else {
			m.order = append(m.order, msg.id)
			m.active[msg.id] = activeItem{label: msg.id, stage: msg.stage}
		}
	case doneMsg:
		if _, exists := m.active[msg.id]; exists {
			delete(m.active, msg.id)
			m.removeOrder(msg.id)
		}
		m.completed++
	case failMsg:
		if _, exists := m.active[msg.id]; exists {
			delete(m.active, msg.id)
			m.removeOrder(msg.id)
		}
		m.completed++
		m.failed++
	case quitMsg:
		m.quitting = true
		return m, tea.Quit
	}
	return m, nil
}

func (m *model) removeOrder(id string) {
	for i, existing := range m.order {
		if existing == id {
			m.order = append(m.order[:i], m.order[i+1:]...)
			return
		}
	}
}

func (m model) View() string {
	if m.quitting {
		return ""
	}
	elapsed := formatDuration(m.now().Sub(m.start))

	if m.total <= 1 && len(m.order) <= 1 {
		var parts []string
		parts = append(parts, m.spinner.View(), m.styles.title.Render(m.title))
		if len(m.order) == 1 {
			item := m.active[m.order[0]]
			if item.stage != "" {
				parts = append(parts, m.styles.muted.Render("·"), m.styles.stage.Render(item.stage))
			}
		} else if m.status != "" {
			parts = append(parts, m.styles.muted.Render("·"), m.styles.stage.Render(m.status))
		}
		parts = append(parts, m.styles.muted.Render(elapsed))
		return "\n\n" + strings.Join(parts, " ") + "\n"
	}

	var b strings.Builder
	b.WriteString("\n\n")
	b.WriteString(m.spinner.View())
	b.WriteByte(' ')
	b.WriteString(m.styles.title.Render(m.title))
	if m.total > 0 {
		b.WriteString("  ")
		b.WriteString(renderBar(m.completed, m.total, 16, m.styles))
		b.WriteByte(' ')
		b.WriteString(m.styles.count.Render(fmt.Sprintf("%d/%d", m.completed, m.total)))
	}
	if m.status != "" && len(m.order) == 0 {
		b.WriteByte(' ')
		b.WriteString(m.styles.muted.Render("·"))
		b.WriteByte(' ')
		b.WriteString(m.styles.stage.Render(m.status))
	}
	b.WriteString("  ")
	b.WriteString(m.styles.muted.Render(elapsed))
	b.WriteByte('\n')
	if len(m.order) > 0 {
		b.WriteString("\n\n")
	}

	colWidth := 16
	for _, id := range m.order {
		label := m.active[id].label
		if label == "" {
			label = id
		}
		if len(label) > colWidth {
			colWidth = len(label)
		}
	}

	for _, id := range m.order {
		item := m.active[id]
		label := item.label
		if label == "" {
			label = id
		}
		b.WriteString("  ")
		b.WriteString(m.styles.muted.Render("·"))
		b.WriteByte(' ')
		b.WriteString(m.styles.label.Render(fmt.Sprintf("%-*s", colWidth, label)))
		if item.stage != "" {
			b.WriteString("  ")
			b.WriteString(m.styles.stage.Render(item.stage))
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func renderBar(done, total, width int, st styles) string {
	if total <= 0 {
		return ""
	}
	filled := (done * width) / total
	if filled > width {
		filled = width
	}
	if filled < 0 {
		filled = 0
	}
	return st.barFill.Render(strings.Repeat("━", filled)) +
		st.barEmpty.Render(strings.Repeat("─", width-filled))
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	mins := int(d / time.Minute)
	secs := int((d % time.Minute) / time.Second)
	return fmt.Sprintf("%dm%02ds", mins, secs)
}

func formatInt(n int) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var out []byte
	rem := len(s) % 3
	if rem > 0 {
		out = append(out, s[:rem]...)
	}
	for i := rem; i < len(s); i += 3 {
		if len(out) > 0 {
			out = append(out, ',')
		}
		out = append(out, s[i:i+3]...)
	}
	return string(out)
}
