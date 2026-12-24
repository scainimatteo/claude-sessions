package main

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTranscript(t *testing.T, configDir, sessionID, content string) {
	t.Helper()
	dir := filepath.Join(configDir, "projects", "-Users-me-proj")
	err := os.MkdirAll(dir, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	err = os.WriteFile(filepath.Join(dir, sessionID+".jsonl"), []byte(content), 0o644)
	if err != nil {
		t.Fatal(err)
	}
}

func TestRenamedInClaude(t *testing.T) {
	configDir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", configDir)

	writeTranscript(t, configDir, "renamed", `{"type":"custom-title","customTitle":"vecchio","sessionId":"renamed"}
{"type":"user","message":{"content":"ciao \"custom-title\""}}
{"type":"custom-title","customTitle":"nuovo","sessionId":"renamed"}
{"type":"assistant","message":{"content":"ok"}}
`)
	writeTranscript(t, configDir, "same", `{"type":"custom-title","customTitle":"titolo","sessionId":"same"}
{"type":"user","message":{"content":"ciao"}}
`)
	writeTranscript(t, configDir, "untitled", `{"type":"user","message":{"content":"ciao"}}
`)

	title, renamed := renamedInClaude("renamed", "vecchio")
	if !renamed || title != "nuovo" {
		t.Fatalf("renamed: got %q %v, want \"nuovo\" true", title, renamed)
	}
	_, renamed = renamedInClaude("same", "titolo")
	if renamed {
		t.Fatal("same: title unchanged, want not renamed")
	}
	_, renamed = renamedInClaude("untitled", "titolo")
	if renamed {
		t.Fatal("untitled: no custom-title, want not renamed")
	}
	_, renamed = renamedInClaude("missing", "titolo")
	if renamed {
		t.Fatal("missing: no transcript, want not renamed")
	}
}
