package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
)

type skillItem struct {
	skill Skill
}

func (i skillItem) Title() string { return i.skill.Name }

func (i skillItem) Description() string {
	if i.skill.Description == "" {
		return "nessuna descrizione"
	}
	return i.skill.Description
}

func (i skillItem) FilterValue() string { return i.skill.Name }

type editorFinishedMsg struct {
	err error
}

// groupedSkillItems adds a header before each group (global skills, then one
// group per project).
func groupedSkillItems(skills []Skill) []list.Item {
	var items []list.Item
	previousGroup := ""
	for _, skill := range skills {
		if skill.Group != previousGroup {
			items = append(items, headerItem{label: skill.Group, kind: headerDate})
			previousGroup = skill.Group
		}
		items = append(items, skillItem{skill: skill})
	}
	return items
}

// editorCommand opens path in $VISUAL or $EDITOR (vi if neither is set).
// The variable may contain arguments, e.g. "code -w".
func editorCommand(path string) *exec.Cmd {
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		editor = "vi"
	}
	parts := strings.Fields(editor)
	args := append(parts[1:], path)
	return exec.Command(parts[0], args...)
}

func openInEditor(path string) tea.Cmd {
	return tea.ExecProcess(editorCommand(path), func(err error) tea.Msg {
		return editorFinishedMsg{err: err}
	})
}

func homeRelative(path string) string {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	inHome := strings.HasPrefix(path, homeDir+"/")
	if !inHome {
		return path
	}
	return "~" + strings.TrimPrefix(path, homeDir)
}

func renderMarkdown(body string, width int) string {
	renderer, err := glamour.NewTermRenderer(glamour.WithStandardStyle("dark"), glamour.WithWordWrap(width))
	if err != nil {
		return body
	}
	rendered, err := renderer.Render(body)
	if err != nil {
		return body
	}
	return rendered
}

// --- skill list ---

func (m *model) refreshSkills() tea.Cmd {
	m.skills = discoverSkills(m.projects)
	previousIndex := m.skillList.Index()
	cmd := m.skillList.SetItems(groupedSkillItems(m.skills))
	skipHeaders(&m.skillList, previousIndex)
	return cmd
}

func (m model) openSkills() (tea.Model, tea.Cmd) {
	m.skillList.ResetFilter()
	m.current = screenSkills
	cmd := m.refreshSkills()
	return m, cmd
}

func (m model) skillCountsFooter() string {
	count := len(m.skills)
	if count == 0 {
		return countsStyle.Render("nessuna skill in ~/.claude/skills né nei progetti")
	}
	return countsStyle.Render(fmt.Sprintf("%d skill", count))
}

func (m model) updateSkills(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyMsg, isKey := msg.(tea.KeyMsg)
	if isKey {
		pressed := keyMsg.String()
		captured := listCapturesKey(m.skillList, pressed)
		if !captured {
			selected, hasSelection := m.skillList.SelectedItem().(skillItem)
			switch pressed {
			case "q", "esc", "h":
				m.current = screenMenu
				return m, nil
			case "enter", "l":
				if hasSelection {
					return m.openSkillView(selected.skill)
				}
				return m, nil
			case "e":
				if hasSelection {
					return m, openInEditor(selected.skill.Path)
				}
				return m, nil
			}
		}
	}

	previousIndex := m.skillList.Index()
	var cmd tea.Cmd
	m.skillList, cmd = m.skillList.Update(msg)
	skipHeaders(&m.skillList, previousIndex)
	return m, cmd
}

// --- skill content view ---

func (m model) openSkillView(skill Skill) (tea.Model, tea.Cmd) {
	m.viewedSkill = skill
	m.current = screenSkillView
	m.layoutSkillView()
	m.skillViewport.GotoTop()
	return m, nil
}

func (m model) skillViewHeader() string {
	width := max(m.width-4, 20)
	lines := []string{
		headingStyle.Render(m.viewedSkill.Name),
		labelStyle.Render(homeRelative(m.viewedSkill.Path)),
	}
	if m.viewedSkill.Description != "" {
		lines = append(lines, lipgloss.NewStyle().Width(width).Render(m.viewedSkill.Description))
	}
	return lipgloss.NewStyle().Padding(1, 2, 0, 2).Render(strings.Join(lines, "\n"))
}

// layoutSkillView sizes the viewport and renders SKILL.md for the current
// width (glamour wraps the text, so it is rendered again on resize).
func (m *model) layoutSkillView() {
	headerHeight := lipgloss.Height(m.skillViewHeader())
	m.skillViewport.Width = m.width
	m.skillViewport.Height = max(m.height-headerHeight-2, 3) // help line + footer

	content, err := os.ReadFile(m.viewedSkill.Path)
	if err != nil {
		m.skillViewport.SetContent("errore nella lettura: " + err.Error())
		return
	}
	_, body := splitFrontmatter(string(content))
	m.skillViewport.SetContent(renderMarkdown(body, max(m.width-4, 20)))
}

func (m model) updateSkillView(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyMsg, isKey := msg.(tea.KeyMsg)
	if isKey {
		pressed := keyMsg.String()
		switch pressed {
		case "q", "esc", "h":
			m.current = screenSkills
			return m, nil
		case "e":
			return m, openInEditor(m.viewedSkill.Path)
		}
	}

	var cmd tea.Cmd
	m.skillViewport, cmd = m.skillViewport.Update(msg)
	return m, cmd
}

func (m model) skillView() string {
	scrolled := int(m.skillViewport.ScrollPercent() * 100)
	help := helpStyle.PaddingLeft(2).Render(fmt.Sprintf("↑/k ↓/j scorri · e apri in editor · esc/h indietro · %d%%", scrolled))
	return m.skillViewHeader() + "\n" + m.skillViewport.View() + "\n" + help
}

// handleEditorFinished reloads the skills, so changes made in the editor
// show up in the list and in the content view.
func (m model) handleEditorFinished(msg editorFinishedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.status = "editor terminato con errore: " + msg.err.Error()
	}
	cmd := m.refreshSkills()
	if m.current != screenSkillView {
		return m, cmd
	}
	for _, skill := range m.skills {
		if skill.Path == m.viewedSkill.Path {
			m.viewedSkill = skill
		}
	}
	m.layoutSkillView()
	return m, cmd
}
