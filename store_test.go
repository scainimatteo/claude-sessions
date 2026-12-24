package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sessionIDs(sessions []Session) string {
	ids := make([]string, 0, len(sessions))
	for _, session := range sessions {
		ids = append(ids, session.ID)
	}
	return strings.Join(ids, ",")
}

func TestStorePinsAndArchive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.json")
	store, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	sessions := []Session{
		{ID: "a", Title: "attiva", ProjectPath: "/p", LastUsedAt: now},
		{ID: "b", Title: "da archiviare", ProjectPath: "/p", LastUsedAt: now.Add(-time.Hour)},
	}
	for _, session := range sessions {
		err = store.Add(session)
		if err != nil {
			t.Fatal(err)
		}
	}

	err = store.Update("b", func(session *Session) { session.Archived = true })
	if err != nil {
		t.Fatal(err)
	}

	pinned, err := store.TogglePin("/p")
	if err != nil || !pinned {
		t.Fatalf("pin: pinned=%v err=%v", pinned, err)
	}

	// reopen from disk to check persistence
	reopened, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}

	visible := reopened.ForProject("/p", false)
	visibleIDs := sessionIDs(visible)
	if visibleIDs != "a" {
		t.Fatalf("visible sessions: %+v", visible)
	}
	all := reopened.ForProject("/p", true)
	allIDs := sessionIDs(all)
	if allIDs != "a,b" {
		t.Fatalf("all sessions: %+v", all)
	}
	stats := reopened.StatsByProject()["/p"]
	if stats.Active != 1 || stats.Archived != 1 {
		t.Fatalf("stats: %+v", stats)
	}
	pinnedSet := reopened.PinnedSet()
	isPinned := pinnedSet["/p"]
	if !isPinned {
		t.Fatal("project should be pinned")
	}

	pinned, err = reopened.TogglePin("/p")
	if err != nil || pinned {
		t.Fatalf("unpin: pinned=%v err=%v", pinned, err)
	}
	pinnedSet = reopened.PinnedSet()
	isPinned = pinnedSet["/p"]
	if isPinned {
		t.Fatal("project should be unpinned")
	}
}

func TestChangedOnDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.json")
	first, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	second, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}

	err = first.Add(Session{ID: "a", Title: "a"})
	if err != nil {
		t.Fatal(err)
	}
	changed := second.ChangedOnDisk()
	if !changed {
		t.Fatal("want changed after a write from another store")
	}
	err = second.load()
	if err != nil {
		t.Fatal(err)
	}
	changed = second.ChangedOnDisk()
	if changed {
		t.Fatal("want unchanged right after load")
	}
}
