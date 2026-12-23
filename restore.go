package main

import (
	"fmt"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Restore of the sessions that were open when the Mac was shut down (or the
// terminal was killed). A session is marked with OpenedAt when claude starts
// and unmarked when the user quits claude: a marked session with no running
// claude process was interrupted.

type restoreRequestedMsg struct{}

// terminationRequested is set when cs receives SIGTERM, as at system shutdown.
var terminationRequested atomic.Bool

func watchTermination() {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM)
	go func() {
		<-signals
		terminationRequested.Store(true)
	}()
}

// terminalAttached reports whether the terminal of this process still exists:
// /dev/tty can't be opened once the tab is gone.
func terminalAttached() bool {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false
	}
	tty.Close()
	return true
}

// quitByUser tells claude being quit by the user apart from claude stopping
// (possibly with a clean exit code) because the terminal or the system is
// shutting down.
func quitByUser(claudeErr error) bool {
	if claudeErr != nil {
		return false
	}
	terminating := terminationRequested.Load()
	attached := terminalAttached()
	return attached && !terminating
}

// refreshInterrupted reloads the sessions that can be restored.
func (m *model) refreshInterrupted() {
	m.reloadStore()
	m.interrupted = m.store.Interrupted(findOpenSessions())
}

// restoreInterrupted reopens every interrupted session in its own tab.
func (m model) restoreInterrupted() (tea.Model, tea.Cmd) {
	m.refreshInterrupted()
	if len(m.interrupted) == 0 {
		m.status = "nessuna sessione da riaprire"
		return m, nil
	}
	app, supported := currentTerminalApp()
	if !supported {
		m.status = "la riapertura delle sessioni funziona solo in iTerm2 e Terminal.app"
		return m, nil
	}

	// one tab at a time, so they keep the order they were opened in
	commands := make([]tea.Cmd, 0, len(m.interrupted))
	for _, session := range m.interrupted {
		commands = append(commands, openInNewTerminalTab(app, m.newTabCommand(session)))
	}
	m.interrupted = nil
	return m, tea.Sequence(commands...)
}

// dismissInterrupted forgets the interrupted sessions without reopening them.
func (m model) dismissInterrupted() (tea.Model, tea.Cmd) {
	for _, session := range m.interrupted {
		err := m.store.Update(session.ID, func(stored *Session) {
			stored.OpenedAt = time.Time{}
		})
		if err != nil {
			m.status = "errore nel salvataggio: " + err.Error()
			return m, nil
		}
	}
	m.interrupted = nil
	return m, nil
}

func (m model) interruptedFooter() string {
	count := len(m.interrupted)
	if count == 0 {
		return ""
	}
	titles := make([]string, 0, count)
	for _, session := range m.interrupted {
		titles = append(titles, session.Title)
	}
	summary := fmt.Sprintf("%d sessioni erano aperte", count)
	if count == 1 {
		summary = "1 sessione era aperta"
	}
	footer := summary + " · R riapri · X ignora · " + strings.Join(titles, ", ")
	// the footer has a single line
	return warningStyle.MaxWidth(max(m.width, 1)).Render(footer)
}
