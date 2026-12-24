package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
)

func claudeConfigDir() string {
	configDir := os.Getenv("CLAUDE_CONFIG_DIR")
	if configDir != "" {
		return configDir
	}
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return ".claude"
	}
	return filepath.Join(homeDir, ".claude")
}

// transcriptExists reports whether Claude Code has written the transcript of
// the session. A session started and closed before sending any message has no
// transcript and cannot be resumed with --resume.
func transcriptExists(sessionID string) bool {
	_, found := transcriptPath(sessionID)
	return found
}

func transcriptPath(sessionID string) (string, bool) {
	pattern := filepath.Join(claudeConfigDir(), "projects", "*", sessionID+".jsonl")
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return "", false
	}
	matchCount := len(matches)
	if matchCount == 0 {
		return "", false
	}
	return matches[0], true
}

// transcriptEntry is the part of a transcript line needed to read the title.
type transcriptEntry struct {
	Type        string `json:"type"`
	CustomTitle string `json:"customTitle"`
}

// transcriptTitle returns the last title Claude Code saved for the session,
// set at launch by --name or later by /rename.
func transcriptTitle(sessionID string) (string, bool) {
	path, found := transcriptPath(sessionID)
	if !found {
		return "", false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	lines := bytes.Split(data, []byte("\n"))
	for index := len(lines) - 1; index >= 0; index-- {
		line := lines[index]
		hasTitle := bytes.Contains(line, []byte(`"custom-title"`))
		if !hasTitle {
			continue
		}
		var entry transcriptEntry
		err = json.Unmarshal(line, &entry)
		if err != nil {
			continue
		}
		if entry.Type != "custom-title" || entry.CustomTitle == "" {
			continue
		}
		return entry.CustomTitle, true
	}
	return "", false
}

// renamedInClaude returns the new title when the session was renamed inside
// Claude (/rename) after being launched with launchedTitle.
func renamedInClaude(sessionID, launchedTitle string) (string, bool) {
	title, found := transcriptTitle(sessionID)
	if !found || title == launchedTitle {
		return "", false
	}
	return title, true
}

func buildClaudeCommand(claudeBin string, session Session) *exec.Cmd {
	args := []string{"--session-id", session.ID}
	resumable := transcriptExists(session.ID)
	if resumable {
		args = []string{"--resume", session.ID}
	}
	args = append(args, "--name", session.Title)

	cmd := exec.Command(claudeBin, args...)
	cmd.Dir = session.ProjectPath
	if session.WorkDir != "" {
		cmd.Dir = session.WorkDir
	}
	return cmd
}
