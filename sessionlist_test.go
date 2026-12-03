package main

import (
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/list"
)

type dateGroupCase struct {
	when     time.Time
	expected string
}

func TestRelativeDateGroup(t *testing.T) {
	location := time.Local
	// Thursday 3 December 2026, 15:00
	now := time.Date(2026, time.December, 3, 15, 0, 0, 0, location)
	cases := []dateGroupCase{
		{time.Date(2026, time.December, 3, 0, 0, 0, 0, location), "Oggi"},
		{time.Date(2026, time.December, 2, 23, 59, 0, 0, location), "Ieri"},
		{time.Date(2026, time.November, 30, 9, 0, 0, 0, location), "Questa settimana"}, // Monday
		{time.Date(2026, time.November, 29, 9, 0, 0, 0, location), "Settimana scorsa"},
		{time.Date(2026, time.November, 23, 0, 0, 0, 0, location), "Settimana scorsa"},
		{time.Date(2026, time.November, 22, 9, 0, 0, 0, location), "Mese scorso"},
		{time.Date(2026, time.October, 31, 9, 0, 0, 0, location), "Ottobre 2026"},
		{time.Date(2025, time.December, 25, 9, 0, 0, 0, location), "Dicembre 2025"},
	}
	for _, testCase := range cases {
		got := relativeDateGroup(testCase.when, now)
		if got != testCase.expected {
			t.Errorf("%s: got %q, want %q", testCase.when, got, testCase.expected)
		}
	}
}

func TestRelativeDateGroupThisMonth(t *testing.T) {
	location := time.Local
	// Monday 21 December 2026: 1-13 December is "this month" but not last week
	now := time.Date(2026, time.December, 21, 10, 0, 0, 0, location)
	got := relativeDateGroup(time.Date(2026, time.December, 10, 10, 0, 0, 0, location), now)
	if got != "Questo mese" {
		t.Fatalf("got %q, want %q", got, "Questo mese")
	}
}

func TestSkipHeaders(t *testing.T) {
	items := []list.Item{
		headerItem{label: "Oggi"},
		sessionItem{session: Session{ID: "1"}},
		headerItem{label: "Ieri"},
		sessionItem{session: Session{ID: "2"}},
	}
	l := list.New(items, newSectionedDelegate(), 80, 40)

	// initial position on the first header: moves to the first session
	skipHeaders(&l, 0)
	assertIndex(t, l, 1, "initial")

	// moving down onto a header: continues down
	l.Select(2)
	skipHeaders(&l, 1)
	assertIndex(t, l, 3, "down")

	// moving up onto a header: continues up
	l.Select(2)
	skipHeaders(&l, 3)
	assertIndex(t, l, 1, "up")

	// moving up onto the first header: nothing above, goes back down
	l.Select(0)
	skipHeaders(&l, 1)
	assertIndex(t, l, 1, "top")
}

func assertIndex(t *testing.T, l list.Model, expected int, step string) {
	t.Helper()
	index := l.Index()
	if index != expected {
		t.Fatalf("%s: index %d, want %d", step, index, expected)
	}
}
