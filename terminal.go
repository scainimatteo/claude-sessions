package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// sessionFlags are the claude flags followed by a session id.
var sessionFlags = map[string]bool{
	"--resume":     true,
	"-r":           true,
	"--session-id": true,
}

// findOpenSessions scans the running processes for claude instances started
// with a session id and returns, for each session id, the terminal device the
// process runs on (e.g. "/dev/ttys003").
func findOpenSessions() map[string]string {
	output, err := exec.Command("ps", "-axo", "tty=,args=").Output()
	if err != nil {
		return nil
	}
	return parseOpenSessions(string(output))
}

func parseOpenSessions(psOutput string) map[string]string {
	open := make(map[string]string)
	for line := range strings.SplitSeq(psOutput, "\n") {
		fields := strings.Fields(line)
		fieldCount := len(fields)
		if fieldCount < 3 {
			continue
		}
		// native binary ("claude --resume …") or script ("node …/claude --resume …")
		program := filepath.Base(fields[1])
		script := fields[2] // full path: the npm entry point is …/claude-code/cli.js
		isClaude := strings.Contains(program, "claude") || strings.Contains(script, "claude")
		if !isClaude {
			continue
		}
		for i := 2; i+1 < fieldCount; i++ {
			flag := fields[i]
			isSessionFlag := sessionFlags[flag]
			if isSessionFlag {
				open[fields[i+1]] = "/dev/" + fields[0]
			}
		}
	}
	return open
}

// openSessionTracker holds the last scan of open sessions. Session items keep
// a pointer to it, so a new scan shows up without rebuilding the list.
type openSessionTracker struct {
	ttys map[string]string
}

func (t *openSessionTracker) refresh() {
	t.ttys = findOpenSessions()
}

func (t *openSessionTracker) isOpen(sessionID string) bool {
	if t == nil {
		return false
	}
	_, open := t.ttys[sessionID]
	return open
}

// --- terminal app integration (Terminal.app, iTerm2) ---

type terminalActionMsg struct {
	err error
}

// terminalApp describes how to drive a terminal emulator with AppleScript.
// Both scripts receive their argument as "item 1 of argv".
type terminalApp struct {
	name string
	// focusTabScript selects the tab attached to a tty ("/dev/ttys003").
	focusTabScript []string
	// newTabScript opens a new tab and runs a shell command in it.
	newTabScript []string
	// newTabErrorHint is appended to the error when opening a tab fails.
	newTabErrorHint string
}

var appleTerminalApp = terminalApp{
	name: "Terminal.app",
	focusTabScript: []string{
		"on run argv",
		"set targetTTY to item 1 of argv",
		`tell application "Terminal"`,
		"repeat with terminalWindow in windows",
		"repeat with terminalTab in tabs of terminalWindow",
		"if tty of terminalTab is targetTTY then",
		"set selected of terminalTab to true",
		"set index of terminalWindow to 1",
		"activate",
		`return "ok"`,
		"end if",
		"end repeat",
		"end repeat",
		"end tell",
		`error "tab non trovata"`,
		"end run",
	},
	// Terminal.app has no scripting command for tabs: cmd+T is simulated,
	// which needs the Accessibility permission for Terminal.
	newTabScript: []string{
		"on run argv",
		"set shellCommand to item 1 of argv",
		`tell application "Terminal" to activate`,
		`tell application "System Events" to keystroke "t" using command down`,
		"delay 0.4",
		`tell application "Terminal" to do script shellCommand in selected tab of front window`,
		"end run",
	},
	newTabErrorHint: "serve il permesso Accessibilità per Terminal in Impostazioni di Sistema → Privacy e sicurezza",
}

var iTermApp = terminalApp{
	name: "iTerm2",
	focusTabScript: []string{
		"on run argv",
		"set targetTTY to item 1 of argv",
		`tell application id "com.googlecode.iterm2"`,
		"repeat with terminalWindow in windows",
		"repeat with terminalTab in tabs of terminalWindow",
		"repeat with terminalSession in sessions of terminalTab",
		"if tty of terminalSession is targetTTY then",
		"select terminalWindow",
		"tell terminalTab to select",
		"tell terminalSession to select",
		"activate",
		`return "ok"`,
		"end if",
		"end repeat",
		"end repeat",
		"end repeat",
		"end tell",
		`error "tab non trovata"`,
		"end run",
	},
	newTabScript: []string{
		"on run argv",
		"set shellCommand to item 1 of argv",
		`tell application id "com.googlecode.iterm2"`,
		"activate",
		"if (count of windows) is 0 then",
		"set targetWindow to (create window with default profile)",
		"set newTab to current tab of targetWindow",
		"else",
		"tell current window",
		"set newTab to (create tab with default profile)",
		"end tell",
		"end if",
		"tell current session of newTab to write text shellCommand",
		"end tell",
		"end run",
	},
	newTabErrorHint: "consenti a iTerm2 di controllare iTerm2 in Impostazioni di Sistema → Privacy e sicurezza → Automazione",
}

// currentTerminalApp returns the terminal emulator cs is running in, if it
// is one we can drive.
func currentTerminalApp() (terminalApp, bool) {
	termProgram := os.Getenv("TERM_PROGRAM")
	switch termProgram {
	case "Apple_Terminal":
		return appleTerminalApp, true
	case "iTerm.app":
		return iTermApp, true
	default:
		return terminalApp{}, false
	}
}

func runAppleScript(lines []string, args ...string) error {
	commandArgs := make([]string, 0, len(lines)*2+len(args))
	for _, line := range lines {
		commandArgs = append(commandArgs, "-e", line)
	}
	commandArgs = append(commandArgs, args...)
	output, err := exec.Command("osascript", commandArgs...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func focusTerminalTab(app terminalApp, tty string) tea.Cmd {
	return func() tea.Msg {
		err := runAppleScript(app.focusTabScript, tty)
		return terminalActionMsg{err: err}
	}
}

func openInNewTerminalTab(app terminalApp, shellCommand string) tea.Cmd {
	return func() tea.Msg {
		err := runAppleScript(app.newTabScript, shellCommand)
		if err != nil {
			err = fmt.Errorf("apertura tab in %s fallita (%s): %w", app.name, app.newTabErrorHint, err)
		}
		return terminalActionMsg{err: err}
	}
}

// currentTTY returns the terminal device cs runs on (e.g. "/dev/ttys003"),
// or "" when stdin is not a terminal.
func currentTTY() string {
	cmd := exec.Command("tty")
	cmd.Stdin = os.Stdin
	output, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func shellCommandLine(args []string) string {
	quoted := make([]string, 0, len(args))
	for _, arg := range args {
		quoted = append(quoted, shellQuote(arg))
	}
	return strings.Join(quoted, " ")
}
