package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"syscall"
	"time"
)

// Session is a Claude Code session tracked by this tool.
type Session struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	ProjectName string    `json:"project_name"`
	ProjectPath string    `json:"project_path"`
	CreatedAt   time.Time `json:"created_at"`
	LastUsedAt  time.Time `json:"last_used_at"`
	// WorkDir overrides ProjectPath as the directory Claude runs in, for
	// sessions imported from another directory (e.g. into Scratch).
	WorkDir  string `json:"work_dir,omitempty"`
	Archived bool   `json:"archived,omitempty"`
	// Started is set once Claude has written the session transcript; it lets
	// us tell a session never used apart from one whose transcript was
	// deleted by Claude's cleanup.
	Started bool `json:"started,omitempty"`
	// OpenedAt is set while Claude runs and cleared when the user quits it;
	// it survives a shutdown, so the session can be restored.
	OpenedAt time.Time `json:"opened_at,omitzero"`
}

// ProjectStats counts the sessions of a project.
type ProjectStats struct {
	Active   int
	Archived int
}

type storeFile struct {
	Sessions       []Session `json:"sessions"`
	PinnedProjects []string  `json:"pinned_projects,omitempty"`
	// CollapseUnpinned hides the projects that aren't pinned.
	CollapseUnpinned bool `json:"collapse_unpinned,omitempty"`
}

// Store persists sessions and pinned projects in a JSON file. Every mutation
// reloads the file first, so two instances of the TUI don't silently drop
// each other's changes.
type Store struct {
	path             string
	sessions         []Session
	pinnedProjects   []string
	collapseUnpinned bool
	// loadedModTime is the modification time of the file at the last load.
	loadedModTime time.Time
}

func defaultConfigDir() (string, error) {
	configHome := os.Getenv("XDG_CONFIG_HOME")
	if configHome == "" {
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		configHome = filepath.Join(homeDir, ".config")
	}
	return filepath.Join(configHome, "claude-sessions"), nil
}

func openStore(path string) (*Store, error) {
	store := &Store{path: path}
	err := store.load()
	if err != nil {
		return nil, err
	}
	return store, nil
}

// ChangedOnDisk reports whether the file was modified after the last load.
func (s *Store) ChangedOnDisk() bool {
	info, err := os.Stat(s.path)
	if err != nil {
		return false
	}
	modTime := info.ModTime()
	return !modTime.Equal(s.loadedModTime)
}

func (s *Store) load() error {
	s.loadedModTime = time.Time{}
	info, statErr := os.Stat(s.path)
	if statErr == nil {
		s.loadedModTime = info.ModTime()
	}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.sessions = nil
		s.pinnedProjects = nil
		s.collapseUnpinned = false
		return nil
	}
	if err != nil {
		return fmt.Errorf("lettura %s: %w", s.path, err)
	}

	var parsed storeFile
	err = json.Unmarshal(data, &parsed)
	if err != nil {
		return fmt.Errorf("parsing %s: %w", s.path, err)
	}
	s.sessions = parsed.Sessions
	s.pinnedProjects = parsed.PinnedProjects
	s.collapseUnpinned = parsed.CollapseUnpinned
	return nil
}

func (s *Store) save() error {
	err := os.MkdirAll(filepath.Dir(s.path), 0o755)
	if err != nil {
		return err
	}

	file := storeFile{Sessions: s.sessions, PinnedProjects: s.pinnedProjects, CollapseUnpinned: s.collapseUnpinned}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}

	tmpPath := s.path + ".tmp"
	err = os.WriteFile(tmpPath, data, 0o600)
	if err != nil {
		return err
	}
	return os.Rename(tmpPath, s.path)
}

// lock takes an exclusive lock shared by every cs instance, released by
// closing the returned file. The store itself can't be locked because save
// replaces it.
func (s *Store) lock() (*os.File, error) {
	err := os.MkdirAll(filepath.Dir(s.path), 0o755)
	if err != nil {
		return nil, err
	}
	lockFile, err := os.OpenFile(s.path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	err = syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX)
	if err != nil {
		lockFile.Close()
		return nil, fmt.Errorf("lock %s: %w", lockFile.Name(), err)
	}
	return lockFile, nil
}

func (s *Store) mutate(apply func()) error {
	lockFile, err := s.lock()
	if err != nil {
		return err
	}
	defer lockFile.Close()

	err = s.load()
	if err != nil {
		return err
	}
	apply()
	return s.save()
}

// Interrupted returns the sessions marked as open that are not running
// anymore, in the order they were opened. Archived sessions are skipped.
func (s *Store) Interrupted(running map[string]string) []Session {
	var result []Session
	for _, session := range s.sessions {
		_, isRunning := running[session.ID]
		wasOpen := !session.OpenedAt.IsZero()
		if wasOpen && !isRunning && !session.Archived {
			result = append(result, session)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].OpenedAt.Before(result[j].OpenedAt)
	})
	return result
}

func (s *Store) Add(session Session) error {
	return s.mutate(func() {
		s.sessions = append(s.sessions, session)
	})
}

func (s *Store) Update(sessionID string, change func(session *Session)) error {
	return s.mutate(func() {
		for i := range s.sessions {
			session := &s.sessions[i]
			if session.ID == sessionID {
				change(session)
			}
		}
	})
}

func (s *Store) Delete(sessionID string) error {
	return s.mutate(func() {
		kept := s.sessions[:0]
		for _, session := range s.sessions {
			if session.ID != sessionID {
				kept = append(kept, session)
			}
		}
		s.sessions = kept
	})
}

func (s *Store) Find(sessionID string) (Session, bool) {
	for _, session := range s.sessions {
		if session.ID == sessionID {
			return session, true
		}
	}
	return Session{}, false
}

// TogglePin pins the project if it isn't pinned, unpins it otherwise.
// It returns the new pinned state.
func (s *Store) TogglePin(projectPath string) (bool, error) {
	pinned := false
	err := s.mutate(func() {
		kept := s.pinnedProjects[:0]
		for _, path := range s.pinnedProjects {
			if path != projectPath {
				kept = append(kept, path)
			}
		}
		pinned = len(kept) == len(s.pinnedProjects)
		if pinned {
			kept = append(kept, projectPath)
		}
		s.pinnedProjects = kept
	})
	return pinned, err
}

func (s *Store) CollapseUnpinned() bool {
	return s.collapseUnpinned
}

func (s *Store) SetCollapseUnpinned(collapse bool) error {
	return s.mutate(func() {
		s.collapseUnpinned = collapse
	})
}

func (s *Store) PinnedSet() map[string]bool {
	pinned := make(map[string]bool, len(s.pinnedProjects))
	for _, path := range s.pinnedProjects {
		pinned[path] = true
	}
	return pinned
}

// ForProject returns the sessions of a project, most recently used first.
func (s *Store) ForProject(projectPath string, includeArchived bool) []Session {
	var result []Session
	for _, session := range s.sessions {
		hidden := session.Archived && !includeArchived
		if session.ProjectPath == projectPath && !hidden {
			result = append(result, session)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].LastUsedAt.After(result[j].LastUsedAt)
	})
	return result
}

func (s *Store) StatsByProject() map[string]ProjectStats {
	stats := make(map[string]ProjectStats)
	for _, session := range s.sessions {
		projectStats := stats[session.ProjectPath]
		if session.Archived {
			projectStats.Archived++
		} else {
			projectStats.Active++
		}
		stats[session.ProjectPath] = projectStats
	}
	return stats
}
