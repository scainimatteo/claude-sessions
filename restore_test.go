package main

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestInterruptedSessions(t *testing.T) {
	now := time.Now()
	store := &Store{sessions: []Session{
		{ID: "second", OpenedAt: now},
		{ID: "first", OpenedAt: now.Add(-time.Hour)},
		{ID: "running", OpenedAt: now},
		{ID: "archived", OpenedAt: now, Archived: true},
		{ID: "closed"},
	}}

	interrupted := store.Interrupted(map[string]string{"running": "/dev/ttys001"})
	got := sessionIDs(interrupted)
	if got != "first,second" {
		t.Fatalf("got %s, want first,second", got)
	}
}

// Restored tabs all write the store at the same time.
func TestConcurrentStoreUpdates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.json")
	const instances = 20

	var group sync.WaitGroup
	for i := range instances {
		group.Go(func() {
			store, err := openStore(path)
			if err != nil {
				t.Error(err)
				return
			}
			err = store.Add(Session{ID: fmt.Sprint(i)})
			if err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()

	store, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	count := len(store.sessions)
	if count != instances {
		t.Fatalf("got %d sessions, want %d", count, instances)
	}
}
