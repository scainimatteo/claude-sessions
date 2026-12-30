package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/google/uuid"
)

type screen int

const (
	screenMenu screen = iota
	screenProjects
	screenSessions
	screenTitleInput
	screenSkills
	screenSkillView
)

type menuAction int

const (
	actionNewSession menuAction = iota
	actionBrowseProjects
	actionScratch
	actionSkills
)

type titleMode int

const (
	titleModeNew titleMode = iota
	titleModeRename
)

const pinMarker = "★ "

var (
	appStyle     = lipgloss.NewStyle().Padding(1, 2)
	headingStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("230")).Background(lipgloss.Color("62")).Padding(0, 1)
	labelStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	helpStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	statusStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("203")).PaddingLeft(2)
	warningStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true).PaddingLeft(2)
	countsStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("244")).PaddingLeft(2)
)

// --- list items ---

type menuItem struct {
	title       string
	description string
	action      menuAction
	scratch     Project // with actionScratch: the scratch space to open
}

func (i menuItem) Title() string       { return i.title }
func (i menuItem) Description() string { return i.description }
func (i menuItem) FilterValue() string { return i.title }

type projectItem struct {
	project Project
	stats   ProjectStats
	pinned  bool
}

func (i projectItem) Title() string {
	if i.pinned {
		return pinMarker + i.project.Name
	}
	return i.project.Name
}

func (i projectItem) Description() string {
	var description string
	switch i.stats.Active {
	case 0:
		description = "nessuna sessione"
	case 1:
		description = "1 sessione"
	default:
		description = fmt.Sprintf("%d sessioni", i.stats.Active)
	}
	if i.stats.Archived > 0 {
		description += fmt.Sprintf(" · %d archiviate", i.stats.Archived)
	}
	return description
}

func (i projectItem) FilterValue() string { return i.project.Name }

type sessionItem struct {
	session   Session
	resumable bool
	tracker   *openSessionTracker
}

const openMarker = "● "

func (i sessionItem) Title() string {
	open := i.tracker.isOpen(i.session.ID)
	if open {
		return openMarker + i.session.Title
	}
	return i.session.Title
}

func (i sessionItem) Description() string {
	description := "ultimo uso " + formatTime(i.session.LastUsedAt)
	open := i.tracker.isOpen(i.session.ID)
	if open {
		description = "aperta in un'altra tab · " + description
	}
	if !i.resumable && i.session.Started {
		description += " · transcript cancellato da Claude"
	}
	if !i.resumable && !i.session.Started {
		description += " · mai avviata"
	}
	return description
}

func (i sessionItem) FilterValue() string { return i.session.Title }

func formatTime(t time.Time) string {
	now := time.Now()
	sameDay := t.Year() == now.Year() && t.YearDay() == now.YearDay()
	if sameDay {
		return "oggi " + t.Format("15:04")
	}
	return t.Format("02/01/2006 15:04")
}

// --- key bindings shown in the list help ---

type listKeyMap struct {
	open           key.Binding
	back           key.Binding
	newSession     key.Binding
	openHere       key.Binding
	pin            key.Binding
	toggleUnpinned key.Binding
	rename         key.Binding
	remove         key.Binding
	move           key.Binding
	archive        key.Binding
	toggleArchived key.Binding
	edit           key.Binding
}

func newListKeyMap() listKeyMap {
	return listKeyMap{
		open:           key.NewBinding(key.WithKeys("enter", "l"), key.WithHelp("enter/l", "apri in nuova tab")),
		back:           key.NewBinding(key.WithKeys("esc", "h"), key.WithHelp("esc/h", "indietro")),
		newSession:     key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "nuova sessione")),
		openHere:       key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "apri qui")),
		pin:            key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "pin")),
		toggleUnpinned: key.NewBinding(key.WithKeys("P"), key.WithHelp("P", "mostra/nascondi non pinnati")),
		rename:         key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "rinomina")),
		remove:         key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "rimuovi")),
		move:           key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "sposta in un altro scratch")),
		archive:        key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "archivia")),
		toggleArchived: key.NewBinding(key.WithKeys("A"), key.WithHelp("A", "mostra archiviate")),
		edit:           key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "apri in editor")),
	}
}

func (k listKeyMap) projectBindings() []key.Binding {
	return []key.Binding{k.open, k.back, k.newSession, k.pin, k.toggleUnpinned}
}

func (k listKeyMap) skillBindings() []key.Binding {
	return []key.Binding{k.open, k.back, k.edit}
}

func (k listKeyMap) sessionShortBindings() []key.Binding {
	return []key.Binding{k.open, k.openHere, k.back, k.newSession, k.archive, k.toggleArchived}
}

func (k listKeyMap) sessionFullBindings() []key.Binding {
	return []key.Binding{k.open, k.openHere, k.back, k.newSession, k.archive, k.toggleArchived, k.rename, k.remove, k.move}
}

// --- model ---

type claudeExitedMsg struct {
	session Session
	err     error
}

type openSessionMsg struct {
	sessionID string
}

type openSessionsTickMsg struct{}

const openSessionsScanInterval = 2 * time.Second

func scheduleOpenSessionsTick() tea.Cmd {
	return tea.Tick(openSessionsScanInterval, func(time.Time) tea.Msg {
		return openSessionsTickMsg{}
	})
}

// appConfig is what main passes to the TUI.
type appConfig struct {
	store           *Store
	projects        []Project
	scratchProjects []Project
	claudeBin       string
	selfPath        string   // this executable, relaunched in new tabs
	baseArgs        []string // flags to relaunch it with the same settings
	openSessionID   string   // session to open right away (-open)
	closeOnExit     bool     // quit when the -open session's claude exits
	returnTTY       string   // tab to focus when quitting (-return-tty)
	ownTTY          string   // tty of this cs, passed to the tabs it opens
	restore         bool     // reopen the interrupted sessions right away (-restore)
}

type model struct {
	store           *Store
	projects        []Project
	scratchProjects []Project
	claudeBin       string
	selfPath        string
	baseArgs        []string
	openSessionID   string
	closeOnExit     bool
	returnTTY       string
	ownTTY          string
	restore         bool
	openTracker     *openSessionTracker
	// interrupted are the sessions that were open at the last shutdown
	interrupted []Session

	current              screen
	pickingForNewSession bool
	selectedProject      Project
	sessionsReturn       screen
	showArchived         bool

	menuList    list.Model
	projectList list.Model
	sessionList list.Model
	skillList   list.Model

	skills        []Skill
	skillViewport viewport.Model
	viewedSkill   Skill

	width  int
	height int

	titleInput  textinput.Model
	titleMode   titleMode
	titleTarget Session
	titleReturn screen

	confirmingDelete bool
	deleteTarget     Session

	activeCount   int
	archivedCount int

	pinnedCount   int
	unpinnedCount int
	// projectsExpandedForFilter shows every project while filtering, even
	// when the unpinned ones are collapsed.
	projectsExpandedForFilter bool

	status string
}

func newModel(config appConfig) model {
	keys := newListKeyMap()

	menuItems := []list.Item{
		menuItem{title: "Nuova sessione", description: "Scegli un progetto e dai un titolo alla sessione", action: actionNewSession},
		menuItem{title: "Progetti", description: "Sfoglia le sessioni salvate per progetto", action: actionBrowseProjects},
	}
	for _, scratch := range config.scratchProjects {
		menuItems = append(menuItems, menuItem{title: scratch.Name, description: "Sessioni non legate a un repository", action: actionScratch, scratch: scratch})
	}
	menuItems = append(menuItems, menuItem{title: "Skill", description: "Le skill di Claude che hai creato, globali e dei progetti", action: actionSkills})
	menuList := newList("Claude sessions", menuItems)
	menuList.SetFilteringEnabled(false)
	menuList.SetShowStatusBar(false)

	projectList := newList("Progetti", nil)
	projectList.SetDelegate(newSectionedDelegate())
	// the built-in status bar would count headers too: counts go in the footer
	projectList.SetShowStatusBar(false)
	projectList.AdditionalShortHelpKeys = keys.projectBindings
	projectList.AdditionalFullHelpKeys = keys.projectBindings

	sessionList := newList("Sessioni", nil)
	sessionList.SetDelegate(newSectionedDelegate())
	// the built-in status bar would count headers too: counts go in the footer
	sessionList.SetShowStatusBar(false)
	sessionList.AdditionalShortHelpKeys = keys.sessionShortBindings
	sessionList.AdditionalFullHelpKeys = keys.sessionFullBindings

	skillList := newList("Skill", nil)
	skillList.SetDelegate(newSectionedDelegate())
	// the built-in status bar would count headers too: counts go in the footer
	skillList.SetShowStatusBar(false)
	skillList.AdditionalShortHelpKeys = keys.skillBindings
	skillList.AdditionalFullHelpKeys = keys.skillBindings

	titleInput := textinput.New()
	titleInput.Placeholder = "titolo della sessione"
	titleInput.CharLimit = 120
	titleInput.Width = 60

	m := model{
		store:           config.store,
		projects:        config.projects,
		scratchProjects: config.scratchProjects,
		claudeBin:       config.claudeBin,
		selfPath:        config.selfPath,
		baseArgs:        config.baseArgs,
		openSessionID:   config.openSessionID,
		closeOnExit:     config.closeOnExit,
		returnTTY:       config.returnTTY,
		ownTTY:          config.ownTTY,
		restore:         config.restore,
		openTracker:     &openSessionTracker{},
		current:         screenMenu,
		menuList:        menuList,
		projectList:     projectList,
		sessionList:     sessionList,
		skillList:       skillList,
		skillViewport:   viewport.New(0, 0),
		titleInput:      titleInput,
	}
	m.refreshProjects()
	m.refreshInterrupted()
	return m
}

func newList(title string, items []list.Item) list.Model {
	l := list.New(items, list.NewDefaultDelegate(), 0, 0)
	l.Title = title
	l.DisableQuitKeybindings()
	// h/l move between screens and d removes a session, so they are taken
	// out of the default page navigation.
	l.KeyMap.PrevPage = key.NewBinding(key.WithKeys("left", "pgup", "b", "u"), key.WithHelp("←/pgup", "pagina prec."))
	l.KeyMap.NextPage = key.NewBinding(key.WithKeys("right", "pgdown", "f"), key.WithHelp("→/pgdn", "pagina succ."))
	return l
}

func (m model) Init() tea.Cmd {
	if m.openSessionID == "" && m.restore {
		restoreRequested := func() tea.Msg {
			return restoreRequestedMsg{}
		}
		return tea.Batch(scheduleOpenSessionsTick(), restoreRequested)
	}
	if m.openSessionID == "" {
		return scheduleOpenSessionsTick()
	}
	sessionID := m.openSessionID
	openRequested := func() tea.Msg {
		return openSessionMsg{sessionID: sessionID}
	}
	return tea.Batch(scheduleOpenSessionsTick(), openRequested)
}

func (m *model) reloadStore() {
	err := m.store.load()
	if err != nil {
		m.status = err.Error()
	}
}

// refreshProjects rebuilds the project list: pinned projects first, then the
// others, both in alphabetical order.
func (m *model) refreshProjects() tea.Cmd {
	m.reloadStore()
	stats := m.store.StatsByProject()
	pinned := m.store.PinnedSet()

	var pinnedItems, otherItems []list.Item
	for _, project := range m.projects {
		item := projectItem{project: project, stats: stats[project.Path], pinned: pinned[project.Path]}
		if item.pinned {
			pinnedItems = append(pinnedItems, item)
		} else {
			otherItems = append(otherItems, item)
		}
	}
	m.pinnedCount = len(pinnedItems)
	m.unpinnedCount = len(otherItems)

	items := pinnedItems
	collapsed := m.unpinnedCollapsed()
	if !collapsed && m.unpinnedCount > 0 {
		if m.pinnedCount > 0 {
			items = append(items, headerItem{label: "Altri progetti", kind: headerSection})
		}
		items = append(items, otherItems...)
	}

	previousIndex := m.projectList.Index()
	cmd := m.projectList.SetItems(items)
	skipHeaders(&m.projectList, previousIndex)
	return cmd
}

// unpinnedCollapsed reports whether the unpinned projects are hidden. They
// are always shown while filtering and when nothing is pinned.
func (m model) unpinnedCollapsed() bool {
	collapse := m.store.CollapseUnpinned()
	return collapse && !m.projectsExpandedForFilter && m.pinnedCount > 0
}

func (m model) projectCountsFooter() string {
	counts := fmt.Sprintf("%d pinnati · %d altri", m.pinnedCount, m.unpinnedCount)
	collapsed := m.unpinnedCollapsed()
	if m.pinnedCount > 0 && collapsed {
		counts += " (P per mostrarli)"
	}
	if m.pinnedCount > 0 && !collapsed && m.unpinnedCount > 0 {
		counts += " (P per nasconderli)"
	}
	return countsStyle.Render(counts)
}

// refreshSessions rebuilds the session list: active sessions grouped by
// relative date, then (if shown) an "Archiviate" section grouped the same way.
func (m *model) refreshSessions() tea.Cmd {
	m.reloadStore()
	var active, archived []Session
	for _, session := range m.store.ForProject(m.selectedProject.Path, true) {
		if session.Archived {
			archived = append(archived, session)
		} else {
			active = append(active, session)
		}
	}
	m.activeCount = len(active)
	m.archivedCount = len(archived)

	m.openTracker.refresh()
	now := time.Now()
	items := groupedSessionItems(active, now, m.openTracker)
	if m.showArchived && m.archivedCount > 0 {
		items = append(items, headerItem{label: "Archiviate", kind: headerSection})
		items = append(items, groupedSessionItems(archived, now, m.openTracker)...)
	}

	m.sessionList.Title = m.selectedProject.Name
	previousIndex := m.sessionList.Index()
	cmd := m.sessionList.SetItems(items)
	skipHeaders(&m.sessionList, previousIndex)
	return cmd
}

func (m model) sessionCountsFooter() string {
	counts := fmt.Sprintf("%d sessioni · %d archiviate", m.activeCount, m.archivedCount)
	if m.archivedCount > 0 && m.showArchived {
		counts += " (A per nasconderle)"
	}
	if m.archivedCount > 0 && !m.showArchived {
		counts += " (A per mostrarle)"
	}
	return countsStyle.Render(counts)
}

// selectProject moves the cursor on the given project, if visible.
func (m *model) selectProject(projectPath string) {
	filterState := m.projectList.FilterState()
	if filterState != list.Unfiltered {
		return
	}
	for index, item := range m.projectList.Items() {
		current, ok := item.(projectItem)
		if ok && current.project.Path == projectPath {
			m.projectList.Select(index)
			return
		}
	}
}

// listCapturesKey reports whether the list must receive the key itself
// (while typing a filter, or esc to clear an applied filter).
func listCapturesKey(l list.Model, pressed string) bool {
	state := l.FilterState()
	if state == list.Filtering {
		return true
	}
	return state == list.FilterApplied && pressed == "esc"
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		listHeight := msg.Height - 1 // footer line
		m.menuList.SetSize(msg.Width, listHeight)
		m.projectList.SetSize(msg.Width, listHeight)
		m.sessionList.SetSize(msg.Width, listHeight)
		m.skillList.SetSize(msg.Width, listHeight)
		m.width = msg.Width
		m.height = msg.Height
		if m.current == screenSkillView {
			m.layoutSkillView()
		}
		return m, nil

	case claudeExitedMsg:
		return m.handleClaudeExited(msg)

	case editorFinishedMsg:
		return m.handleEditorFinished(msg)

	case openSessionMsg:
		return m.openRequestedSession(msg.sessionID)

	case restoreRequestedMsg:
		return m.restoreInterrupted()

	case openSessionsTickMsg:
		tickCmd := scheduleOpenSessionsTick()
		if m.current != screenSessions {
			return m, tickCmd
		}
		// another cs tab may have changed the sessions (title, archive...)
		changed := m.store.ChangedOnDisk()
		if !changed {
			m.openTracker.refresh()
			return m, tickCmd
		}
		listCmd := m.refreshSessions()
		return m, tea.Batch(listCmd, tickCmd)

	case terminalActionMsg:
		if msg.err != nil {
			m.status = msg.err.Error()
		}
		return m, nil

	case tea.KeyMsg:
		pressed := msg.String()
		if pressed == "ctrl+c" {
			return m, tea.Quit
		}
		m.status = ""
	}

	switch m.current {
	case screenProjects:
		return m.updateProjects(msg)
	case screenSessions:
		return m.updateSessions(msg)
	case screenTitleInput:
		return m.updateTitleInput(msg)
	case screenSkills:
		return m.updateSkills(msg)
	case screenSkillView:
		return m.updateSkillView(msg)
	default:
		return m.updateMenu(msg)
	}
}

func (m model) updateMenu(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyMsg, isKey := msg.(tea.KeyMsg)
	if isKey {
		pressed := keyMsg.String()
		switch pressed {
		case "q", "esc":
			return m, tea.Quit
		case "R":
			return m.restoreInterrupted()
		case "X":
			return m.dismissInterrupted()
		case "enter", "l":
			selected, ok := m.menuList.SelectedItem().(menuItem)
			if !ok {
				return m, nil
			}
			switch selected.action {
			case actionScratch:
				return m.openSessions(selected.scratch, screenMenu)
			case actionSkills:
				return m.openSkills()
			case actionNewSession:
				return m.openProjects(true)
			default:
				return m.openProjects(false)
			}
		}
	}

	var cmd tea.Cmd
	m.menuList, cmd = m.menuList.Update(msg)
	return m, cmd
}

func (m model) openProjects(pickForNewSession bool) (tea.Model, tea.Cmd) {
	m.pickingForNewSession = pickForNewSession
	m.projectList.Title = "Progetti"
	if pickForNewSession {
		m.projectList.Title = "Nuova sessione · scegli il progetto"
	}
	m.projectList.ResetFilter()
	m.projectsExpandedForFilter = false
	m.current = screenProjects
	cmd := m.refreshProjects()
	return m, cmd
}

func (m model) openSessions(project Project, returnTo screen) (tea.Model, tea.Cmd) {
	m.selectedProject = project
	m.sessionsReturn = returnTo
	m.current = screenSessions
	m.confirmingDelete = false
	m.sessionList.ResetFilter()
	cmd := m.refreshSessions()
	return m, cmd
}

func (m model) updateProjects(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyMsg, isKey := msg.(tea.KeyMsg)
	if isKey {
		pressed := keyMsg.String()
		captured := listCapturesKey(m.projectList, pressed)
		if !captured {
			selected, hasSelection := m.projectList.SelectedItem().(projectItem)
			switch pressed {
			case "q", "esc", "h":
				m.current = screenMenu
				return m, nil
			case "p":
				if hasSelection {
					return m.togglePin(selected.project)
				}
				return m, nil
			case "P":
				collapse := !m.store.CollapseUnpinned()
				err := m.store.SetCollapseUnpinned(collapse)
				if err != nil {
					m.status = "errore nel salvataggio: " + err.Error()
					return m, nil
				}
				cmd := m.refreshProjects()
				return m, cmd
			case "/":
				// search all projects, then let the list start filtering
				collapsed := m.unpinnedCollapsed()
				if collapsed {
					m.projectsExpandedForFilter = true
					m.refreshProjects()
				}
			case "enter", "l", "n":
				if !hasSelection {
					return m, nil
				}
				if m.pickingForNewSession || pressed == "n" {
					m.selectedProject = selected.project
					cmd := m.startTitleInput(titleModeNew, Session{}, screenProjects)
					return m, cmd
				}
				return m.openSessions(selected.project, screenProjects)
			}
		}
	}

	previousIndex := m.projectList.Index()
	var cmd tea.Cmd
	m.projectList, cmd = m.projectList.Update(msg)
	skipHeaders(&m.projectList, previousIndex)

	filterState := m.projectList.FilterState()
	if m.projectsExpandedForFilter && filterState == list.Unfiltered {
		m.projectsExpandedForFilter = false
		refreshCmd := m.refreshProjects()
		return m, tea.Batch(cmd, refreshCmd)
	}
	return m, cmd
}

func (m model) togglePin(project Project) (tea.Model, tea.Cmd) {
	_, err := m.store.TogglePin(project.Path)
	if err != nil {
		m.status = "errore nel salvataggio: " + err.Error()
		return m, nil
	}
	cmd := m.refreshProjects()
	m.selectProject(project.Path)
	return m, cmd
}

func (m model) updateSessions(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyMsg, isKey := msg.(tea.KeyMsg)

	if isKey && m.confirmingDelete {
		m.confirmingDelete = false
		pressed := keyMsg.String()
		if pressed != "y" {
			return m, nil
		}
		err := m.store.Delete(m.deleteTarget.ID)
		if err != nil {
			m.status = "errore nella rimozione: " + err.Error()
			return m, nil
		}
		cmd := m.refreshSessions()
		return m, cmd
	}

	if isKey {
		pressed := keyMsg.String()
		captured := listCapturesKey(m.sessionList, pressed)
		if !captured {
			selected, hasSelection := m.sessionList.SelectedItem().(sessionItem)
			switch pressed {
			case "q", "esc", "h":
				if m.sessionsReturn == screenMenu {
					m.current = screenMenu
					return m, nil
				}
				return m.openProjects(false)
			case "n":
				cmd := m.startTitleInput(titleModeNew, Session{}, screenSessions)
				return m, cmd
			case "enter", "l":
				if hasSelection {
					return m.openSession(selected.session)
				}
				return m, nil
			case "t":
				if hasSelection {
					return m.launchClaude(selected.session)
				}
				return m, nil
			case "a":
				if hasSelection {
					return m.toggleArchive(selected.session)
				}
				return m, nil
			case "A":
				m.showArchived = !m.showArchived
				cmd := m.refreshSessions()
				return m, cmd
			case "r":
				if hasSelection {
					cmd := m.startTitleInput(titleModeRename, selected.session, screenSessions)
					return m, cmd
				}
				return m, nil
			case "m":
				if hasSelection {
					return m.moveToNextScratch(selected.session)
				}
				return m, nil
			case "d":
				if hasSelection {
					m.confirmingDelete = true
					m.deleteTarget = selected.session
				}
				return m, nil
			}
		}
	}

	previousIndex := m.sessionList.Index()
	var cmd tea.Cmd
	m.sessionList, cmd = m.sessionList.Update(msg)
	skipHeaders(&m.sessionList, previousIndex)
	return m, cmd
}

func (m model) toggleArchive(session Session) (tea.Model, tea.Cmd) {
	archived := !session.Archived
	err := m.store.Update(session.ID, func(stored *Session) {
		stored.Archived = archived
	})
	if err != nil {
		m.status = "errore nel salvataggio: " + err.Error()
		return m, nil
	}
	if archived && !m.showArchived {
		m.status = fmt.Sprintf("\"%s\" archiviata · A per mostrare le archiviate", session.Title)
	}
	cmd := m.refreshSessions()
	return m, cmd
}

func (m *model) startTitleInput(mode titleMode, target Session, returnTo screen) tea.Cmd {
	m.titleMode = mode
	m.titleTarget = target
	m.titleReturn = returnTo
	m.titleInput.Reset()
	if mode == titleModeRename {
		m.titleInput.SetValue(target.Title)
		m.titleInput.CursorEnd()
	}
	m.current = screenTitleInput
	return m.titleInput.Focus()
}

func (m model) updateTitleInput(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyMsg, isKey := msg.(tea.KeyMsg)
	if isKey {
		pressed := keyMsg.String()
		switch pressed {
		case "esc":
			m.titleInput.Blur()
			m.current = m.titleReturn
			return m, nil
		case "enter":
			return m.submitTitle(true)
		case "ctrl+t":
			return m.submitTitle(false)
		}
	}

	var cmd tea.Cmd
	m.titleInput, cmd = m.titleInput.Update(msg)
	return m, cmd
}

func (m model) submitTitle(inNewTab bool) (tea.Model, tea.Cmd) {
	title := strings.TrimSpace(m.titleInput.Value())
	if title == "" {
		m.status = "il titolo non può essere vuoto"
		return m, nil
	}
	m.titleInput.Blur()

	if m.titleMode == titleModeRename {
		err := m.store.Update(m.titleTarget.ID, func(session *Session) {
			session.Title = title
		})
		if err != nil {
			m.status = "errore nel salvataggio: " + err.Error()
		}
		m.current = screenSessions
		cmd := m.refreshSessions()
		return m, cmd
	}

	now := time.Now()
	session := Session{
		ID:          uuid.NewString(),
		Title:       title,
		ProjectName: m.selectedProject.Name,
		ProjectPath: m.selectedProject.Path,
		CreatedAt:   now,
		LastUsedAt:  now,
	}
	err := m.store.Add(session)
	if err != nil {
		m.status = "errore nel salvataggio: " + err.Error()
		m.current = m.titleReturn
		return m, nil
	}
	_, supported := currentTerminalApp()
	if !inNewTab || !supported {
		return m.launchClaude(session)
	}

	project := m.projectFor(session)
	updated, listCmd := m.openSessions(project, m.returnScreenFor(project))
	opened, tabCmd := updated.(model).openInNewTab(session)
	return opened, tea.Batch(listCmd, tabCmd)
}

func (m model) projectFor(session Session) Project {
	scratch, isScratch := m.scratchFor(session.ProjectPath)
	if isScratch {
		return scratch
	}
	return Project{Name: session.ProjectName, Path: session.ProjectPath}
}

// scratchFor returns the scratch space whose working directory is path.
func (m model) scratchFor(path string) (Project, bool) {
	for _, scratch := range m.scratchProjects {
		if scratch.Path == path {
			return scratch, true
		}
	}
	return Project{}, false
}

// returnScreenFor is where esc goes from the session list of the project.
func (m model) returnScreenFor(project Project) screen {
	_, isScratch := m.scratchFor(project.Path)
	if isScratch {
		return screenMenu
	}
	return screenProjects
}

// moveToNextScratch moves a scratch session to the next scratch space.
func (m model) moveToNextScratch(session Session) (tea.Model, tea.Cmd) {
	current := -1
	for index, scratch := range m.scratchProjects {
		if scratch.Path == session.ProjectPath {
			current = index
		}
	}
	scratchCount := len(m.scratchProjects)
	if current < 0 || scratchCount < 2 {
		m.status = "solo le sessioni scratch si possono spostare"
		return m, nil
	}
	target := m.scratchProjects[(current+1)%scratchCount]

	// claude finds the transcript from the directory it was started in:
	// a started session keeps running from its old directory
	keepDir := transcriptExists(session.ID) && session.WorkDir == ""
	err := m.store.Update(session.ID, func(stored *Session) {
		if keepDir {
			stored.WorkDir = stored.ProjectPath
		}
		stored.ProjectPath = target.Path
		stored.ProjectName = target.Name
	})
	if err != nil {
		m.status = "errore nel salvataggio: " + err.Error()
		return m, nil
	}
	m.status = fmt.Sprintf("\"%s\" spostata in %s", session.Title, target.Name)
	cmd := m.refreshSessions()
	return m, cmd
}

// blockIfOpen focuses the tab of a session already running in another
// terminal tab instead of opening it twice.
func (m model) blockIfOpen(session Session) (model, tea.Cmd, bool) {
	openSessions := findOpenSessions()
	tty, alreadyOpen := openSessions[session.ID]
	if !alreadyOpen {
		return m, nil, false
	}
	m.status = fmt.Sprintf("\"%s\" è già aperta in un'altra tab", session.Title)
	app, supported := currentTerminalApp()
	if !supported {
		return m, nil, true
	}
	return m, focusTerminalTab(app, tty), true
}

// openSession opens the session in a new tab, or in this tab when the
// terminal can't open tabs.
func (m model) openSession(session Session) (tea.Model, tea.Cmd) {
	_, supported := currentTerminalApp()
	if !supported {
		return m.launchClaude(session)
	}
	return m.openInNewTab(session)
}

func (m model) openInNewTab(session Session) (tea.Model, tea.Cmd) {
	app, supported := currentTerminalApp()
	if !supported {
		m.status = "l'apertura in una nuova tab funziona solo in iTerm2 e Terminal.app"
		return m, nil
	}
	blocked, focusCmd, isOpen := m.blockIfOpen(session)
	if isOpen {
		return blocked, focusCmd
	}
	return m, openInNewTerminalTab(app, m.newTabCommand(session))
}

// newTabCommand is the shell command that opens the session in a new tab: it
// quits cs when claude exits, then "&& exit" ends the shell so the terminal
// closes the tab; focus goes back to this tab.
func (m model) newTabCommand(session Session) string {
	args := append([]string{m.selfPath}, m.baseArgs...)
	args = append(args, "-open", session.ID, "-close-on-exit")
	if m.ownTTY != "" {
		args = append(args, "-return-tty", m.ownTTY)
	}
	return shellCommandLine(args) + " && exit"
}

// openRequestedSession handles -open: shows the session list of the
// session's project and launches claude right away.
func (m model) openRequestedSession(sessionID string) (tea.Model, tea.Cmd) {
	session, found := m.store.Find(sessionID)
	if !found {
		m.status = "sessione non trovata: " + sessionID
		return m, nil
	}
	blocked, focusCmd, isOpen := m.blockIfOpen(session)
	if isOpen && m.closeOnExit {
		// nothing to do in this tab: focus the open session and quit
		return blocked, tea.Sequence(focusCmd, tea.Quit)
	}

	project := m.projectFor(session)
	updated, listCmd := m.openSessions(project, m.returnScreenFor(project))
	launched, launchCmd := updated.(model).launchClaude(session)
	return launched, tea.Batch(listCmd, launchCmd)
}

// quitToReturnTab focuses the tab that opened this one, then quits.
func (m model) quitToReturnTab() tea.Cmd {
	app, supported := currentTerminalApp()
	if !supported || m.returnTTY == "" {
		return tea.Quit
	}
	return tea.Sequence(focusTerminalTab(app, m.returnTTY), tea.Quit)
}

func (m model) launchClaude(session Session) (tea.Model, tea.Cmd) {
	blocked, focusCmd, isOpen := m.blockIfOpen(session)
	if isOpen {
		return blocked, focusCmd
	}

	now := time.Now()
	err := m.store.Update(session.ID, func(stored *Session) {
		stored.LastUsedAt = now
		stored.OpenedAt = now
	})
	if err != nil {
		m.status = "errore nel salvataggio: " + err.Error()
		return m, nil
	}

	cmd := buildClaudeCommand(m.claudeBin, session)
	return m, tea.ExecProcess(cmd, func(execErr error) tea.Msg {
		return claudeExitedMsg{session: session, err: execErr}
	})
}

func (m model) handleClaudeExited(msg claudeExitedMsg) (tea.Model, tea.Cmd) {
	started := transcriptExists(msg.session.ID)
	closed := quitByUser(msg.err)
	// a /rename inside claude wins, otherwise the next launch would pass the
	// old title back with --name
	renamedTitle, renamed := renamedInClaude(msg.session.ID, msg.session.Title)
	if started || closed || renamed {
		err := m.store.Update(msg.session.ID, func(stored *Session) {
			if started {
				stored.Started = true
			}
			if renamed {
				stored.Title = renamedTitle
			}
			if closed {
				stored.OpenedAt = time.Time{}
			}
		})
		if err != nil {
			m.status = "errore nel salvataggio: " + err.Error()
		}
	}
	if msg.err != nil {
		m.status = "claude terminato con errore: " + msg.err.Error()
	}

	// tab opened with t: close it, unless there is an error to show
	if m.closeOnExit && msg.session.ID == m.openSessionID && msg.err == nil {
		return m, m.quitToReturnTab()
	}

	m.pickingForNewSession = false
	project := m.projectFor(msg.session)
	projectsCmd := m.refreshProjects()
	updated, sessionsCmd := m.openSessions(project, m.returnScreenFor(project))
	return updated, tea.Batch(sessionsCmd, projectsCmd)
}

func (m model) View() string {
	var body string
	switch m.current {
	case screenProjects:
		body = m.projectList.View()
	case screenSessions:
		body = m.sessionList.View()
	case screenTitleInput:
		body = m.titleView()
	case screenSkills:
		body = m.skillList.View()
	case screenSkillView:
		body = m.skillView()
	default:
		body = m.menuList.View()
	}

	footer := statusStyle.Render(m.status)
	if m.current == screenMenu && m.status == "" {
		footer = m.interruptedFooter()
	}
	if m.current == screenSessions && m.status == "" {
		footer = m.sessionCountsFooter()
	}
	if m.current == screenProjects && m.status == "" {
		footer = m.projectCountsFooter()
	}
	if m.current == screenSkills && m.status == "" {
		footer = m.skillCountsFooter()
	}
	if m.current == screenSessions && m.confirmingDelete {
		prompt := fmt.Sprintf("Rimuovere \"%s\" dalla lista? Il transcript di Claude resta su disco. [y/N]", m.deleteTarget.Title)
		footer = warningStyle.Render(prompt)
	}
	return body + "\n" + footer
}

func (m model) titleView() string {
	heading := "Nuova sessione"
	if m.titleMode == titleModeRename {
		heading = "Rinomina sessione"
	}
	lines := []string{
		headingStyle.Render(heading),
		"",
		labelStyle.Render("Progetto: ") + m.selectedProject.Name,
		"",
		m.titleInput.View(),
		"",
		helpStyle.Render(m.titleHelp()),
	}
	return appStyle.Render(strings.Join(lines, "\n"))
}

func (m model) titleHelp() string {
	if m.titleMode == titleModeRename {
		return "enter conferma · esc annulla"
	}
	return "enter apri in nuova tab · ctrl+t apri qui · esc annulla"
}
