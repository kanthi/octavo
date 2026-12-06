// Package progress defines a lightweight, dependency-free interface for
// reporting live build and publish status to the CLI without coupling core
// packages to a terminal UI library.
package progress

// Reporter receives live status updates during long-running operations such as
// book rendering, parallel library builds, and publishing. Implementations
// must be safe for concurrent use from multiple goroutines.
type Reporter interface {
	// SetTotal sets the total number of top-level work items (for example,
	// books in a library). Zero or negative values hide the [done/total] counter.
	SetTotal(n int)
	// SetStatus sets a brief top-level status message (for example, "portal").
	SetStatus(status string)
	// Start marks a unit of work as active.
	Start(id, label string)
	// Update updates the active stage of a running unit of work (for example,
	// "html", "epub", "pdf (typst)").
	Update(id, stage string)
	// Done marks a unit of work as completed.
	Done(id string)
	// Fail marks a unit of work as failed.
	Fail(id string, err error)
}

// Nop is a Reporter that ignores all events.
type Nop struct{}

func (Nop) SetTotal(int)        {}
func (Nop) SetStatus(string)    {}
func (Nop) Start(string, string) {}
func (Nop) Update(string, string) {}
func (Nop) Done(string)         {}
func (Nop) Fail(string, error)  {}

// OrNop returns r when non-nil, or a Nop reporter otherwise.
func OrNop(r Reporter) Reporter {
	if r == nil {
		return Nop{}
	}
	return r
}
