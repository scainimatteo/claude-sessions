package main

import (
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
	pattern := filepath.Join(claudeConfigDir(), "projects", "*", sessionID+".jsonl")
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return false
	}
	return len(matches) > 0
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
