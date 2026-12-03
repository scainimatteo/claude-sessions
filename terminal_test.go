package main

import (
	"reflect"
	"testing"
)

func TestParseOpenSessions(t *testing.T) {
	psOutput := `ttys000  /Users/me/.local/bin/claude --resume 33488cd2-0e23-423a-9dc9-dfb6de0b1a6f --name TUI claude-sessions
ttys001  claude --session-id 11111111-1111-1111-1111-111111111111 --name nuova
ttys002  node /usr/local/lib/node_modules/@anthropic-ai/claude-code/cli.js -r 22222222-2222-2222-2222-222222222222
ttys003  claude-sessions -open 33333333-3333-3333-3333-333333333333
ttys004  /bin/zsh -c grep --resume 44444444-4444-4444-4444-444444444444
??       /Applications/Claude.app/Contents/MacOS/Claude
`
	expected := map[string]string{
		"33488cd2-0e23-423a-9dc9-dfb6de0b1a6f": "/dev/ttys000",
		"11111111-1111-1111-1111-111111111111": "/dev/ttys001",
		"22222222-2222-2222-2222-222222222222": "/dev/ttys002",
	}
	got := parseOpenSessions(psOutput)
	equal := reflect.DeepEqual(got, expected)
	if !equal {
		t.Fatalf("got %v, want %v", got, expected)
	}
}

func TestShellCommandLine(t *testing.T) {
	got := shellCommandLine([]string{"/path/cs", "-root", "/Users/me/My Projects", "-open", "it's"})
	expected := `'/path/cs' '-root' '/Users/me/My Projects' '-open' 'it'\''s'`
	if got != expected {
		t.Fatalf("got %s, want %s", got, expected)
	}
}
