package main

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/lipgloss"
)

type headerKind int

const (
	headerDate headerKind = iota
	headerSection
)

// headerItem is a non-selectable row of the session list: either the
// "Archiviate" section title or a relative-date group ("Oggi", "Ieri", ...).
type headerItem struct {
	label string
	kind  headerKind
}

// FilterValue is empty so headers never match a filter and disappear while
// filtering.
func (h headerItem) FilterValue() string { return "" }

var (
	sectionHeaderStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("230")).Background(lipgloss.Color("240")).Padding(0, 1).MarginLeft(2)
	dateHeaderStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("141")).Bold(true).PaddingLeft(2)
	dateRuleStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("238")).PaddingLeft(2)
)

const maxRuleWidth = 60

// sectionedDelegate renders items like the default delegate and headers as
// two-line separators, so every row keeps the same height.
type sectionedDelegate struct {
	list.DefaultDelegate
}

func newSectionedDelegate() sectionedDelegate {
	return sectionedDelegate{DefaultDelegate: list.NewDefaultDelegate()}
}

func (d sectionedDelegate) Render(w io.Writer, m list.Model, index int, item list.Item) {
	header, isHeader := item.(headerItem)
	if !isHeader {
		d.DefaultDelegate.Render(w, m, index, item)
		return
	}

	if header.kind == headerSection {
		fmt.Fprint(w, sectionHeaderStyle.Render(header.label)+"\n")
		return
	}

	ruleWidth := min(m.Width()-4, maxRuleWidth)
	ruleWidth = max(ruleWidth, len(header.label))
	fmt.Fprint(w, dateHeaderStyle.Render(header.label)+"\n"+dateRuleStyle.Render(strings.Repeat("─", ruleWidth)))
}

var italianMonths = [...]string{
	"Gennaio", "Febbraio", "Marzo", "Aprile", "Maggio", "Giugno",
	"Luglio", "Agosto", "Settembre", "Ottobre", "Novembre", "Dicembre",
}

// relativeDateGroup returns the group label of t relative to now. Labels are
// monotonic: walking sessions from the most recent, each label appears in a
// single contiguous block.
func relativeDateGroup(t time.Time, now time.Time) string {
	location := now.Location()
	t = t.In(location)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
	yesterday := today.AddDate(0, 0, -1)
	daysSinceMonday := (int(today.Weekday()) + 6) % 7
	thisWeek := today.AddDate(0, 0, -daysSinceMonday)
	lastWeek := thisWeek.AddDate(0, 0, -7)
	thisMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, location)
	lastMonth := thisMonth.AddDate(0, -1, 0)

	switch {
	case !t.Before(today):
		return "Oggi"
	case !t.Before(yesterday):
		return "Ieri"
	case !t.Before(thisWeek):
		return "Questa settimana"
	case !t.Before(lastWeek):
		return "Settimana scorsa"
	case !t.Before(thisMonth):
		return "Questo mese"
	case !t.Before(lastMonth):
		return "Mese scorso"
	default:
		return fmt.Sprintf("%s %d", italianMonths[t.Month()-1], t.Year())
	}
}

// groupedSessionItems turns sessions (most recent first) into list items with
// a date header before each group.
func groupedSessionItems(sessions []Session, now time.Time, tracker *openSessionTracker) []list.Item {
	var items []list.Item
	previousGroup := ""
	for _, session := range sessions {
		group := relativeDateGroup(session.LastUsedAt, now)
		if group != previousGroup {
			items = append(items, headerItem{label: group, kind: headerDate})
			previousGroup = group
		}
		items = append(items, sessionItem{session: session, resumable: transcriptExists(session.ID), tracker: tracker})
	}
	return items
}

// skipHeaders moves the cursor off a header row, continuing in the direction
// the cursor was moving (down when it didn't move), or the other way when
// there is no session left in that direction.
func skipHeaders(l *list.Model, previousIndex int) {
	items := l.VisibleItems()
	index := l.Index()
	direction := 1
	if index < previousIndex {
		direction = -1
	}

	for _, step := range []int{direction, -direction} {
		for i := index; i >= 0 && i < len(items); i += step {
			_, isHeader := items[i].(headerItem)
			if !isHeader {
				if i != index {
					l.Select(i)
				}
				return
			}
		}
	}
}
