package ui

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestIsInteractiveNonTTY(t *testing.T) {
	var buf bytes.Buffer
	if IsInteractive(&buf) {
		t.Fatal("bytes.Buffer should not be treated as interactive")
	}
}

func TestModelSingleBookView(t *testing.T) {
	base := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	m := newModel(`Rendering "Go Mastery"`)
	m.start = base
	m.now = func() time.Time { return base.Add(1500 * time.Millisecond) }

	next, _ := m.Update(startMsg{id: "Go Mastery", label: "Go Mastery"})
	next, _ = next.Update(updateMsg{id: "Go Mastery", stage: "pdf (typst)"})
	view := next.View()
	for _, want := range []string{`Rendering "Go Mastery"`, "pdf (typst)", "1.5s"} {
		if !strings.Contains(view, want) {
			t.Errorf("view %q missing %q", view, want)
		}
	}
	if lines := strings.Count(strings.TrimLeft(view, "\n"), "\n"); lines != 1 {
		t.Errorf("single-book view should have 1 content line, got %d:\n%s", lines, view)
	}

	next, _ = next.Update(quitMsg{})
	if got := next.View(); got != "" {
		t.Errorf("quitting view should be empty, got %q", got)
	}
}

func TestModelLibraryMultiBookView(t *testing.T) {
	base := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	m := newModel(`Building library "Notes"`)
	m.start = base
	m.now = func() time.Time { return base.Add(3 * time.Second) }

	next, _ := m.Update(setTotalMsg(4))
	next, _ = next.Update(startMsg{id: "Writing-Kernel-with-AI", label: "Writing-Kernel-with-AI"})
	next, _ = next.Update(updateMsg{id: "Writing-Kernel-with-AI", stage: "pdf (typst)"})
	next, _ = next.Update(startMsg{id: "Linux", label: "Linux"})
	next, _ = next.Update(updateMsg{id: "Linux", stage: "html"})
	next, _ = next.Update(doneMsg{id: "Linux"})

	view := next.View()
	for _, want := range []string{`Building library "Notes"`, "1/4", "Writing-Kernel-with-AI", "pdf (typst)", "3.0s"} {
		if !strings.Contains(view, want) {
			t.Errorf("view %q missing %q", view, want)
		}
	}
	if strings.Contains(view, "Linux") {
		t.Errorf("completed book should be removed from active rows:\n%s", view)
	}
}

func TestPrintLibrarySummary(t *testing.T) {
	var buf bytes.Buffer
	PrintLibrarySummary(&buf, LibrarySummary{
		Title:      "My Notes",
		TotalBooks: 2,
		Built:      2,
		Duration:   4200 * time.Millisecond,
		Portal:     "public/index.html",
		Books: []LibraryBook{
			{Name: "Go", Chapters: 550, Added: 1, Formats: []string{"html", "pdf", "epub"}, Duration: 2100 * time.Millisecond},
			{Name: "Writing-Kernel-with-AI", Chapters: 53, Formats: []string{"html", "pdf"}, Duration: 800 * time.Millisecond},
		},
	})
	out := buf.String()
	for _, want := range []string{`Library "My Notes"`, "2/2 books", "603 chapters", "4.2s", "550 ch", "+1 auto-added", "Writing-Kernel-with-AI", "public/index.html"} {
		if !strings.Contains(out, want) {
			t.Errorf("summary missing %q:\n%s", want, out)
		}
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	lastLine := lines[len(lines)-1]
	for _, want := range []string{`Library "My Notes"`, "2/2 books", "603 chapters", "4.2s"} {
		if !strings.Contains(lastLine, want) {
			t.Errorf("last line %q missing %q:\n%s", lastLine, want, out)
		}
	}
}
