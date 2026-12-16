package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

const globalSkillsGroup = "Globali"

// Skill is a Claude Code skill defined by a SKILL.md file.
type Skill struct {
	Name        string
	Description string
	Group       string // "Globali" or the project name
	Path        string // absolute path of SKILL.md
}

type skillFrontmatter struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

// discoverSkills returns the global skills (~/.claude/skills/<name>/SKILL.md)
// followed by the skills of each project (<project>/.claude/skills/<name>/SKILL.md).
// Only one level is scanned, so ~/.claude/skills/synced (skills synced from
// claude.ai, not created locally) is left out.
func discoverSkills(projects []Project) []Skill {
	skills := skillsInDir(filepath.Join(claudeConfigDir(), "skills"), globalSkillsGroup)
	for _, project := range projects {
		projectSkills := skillsInDir(filepath.Join(project.Path, ".claude", "skills"), project.Name)
		skills = append(skills, projectSkills...)
	}
	return skills
}

func skillsInDir(dir string, group string) []Skill {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	var skills []Skill
	for _, entry := range entries {
		skillPath := filepath.Join(dir, entry.Name(), "SKILL.md")
		content, readErr := os.ReadFile(skillPath)
		if readErr != nil {
			continue
		}
		frontmatter, _ := splitFrontmatter(string(content))
		skills = append(skills, newSkill(entry.Name(), group, skillPath, frontmatter))
	}
	sort.Slice(skills, func(i, j int) bool {
		return strings.ToLower(skills[i].Name) < strings.ToLower(skills[j].Name)
	})
	return skills
}

func newSkill(dirName string, group string, path string, frontmatter string) Skill {
	var parsed skillFrontmatter
	err := yaml.Unmarshal([]byte(frontmatter), &parsed)
	if err != nil {
		parsed = skillFrontmatter{}
	}
	skill := Skill{
		Name:        strings.TrimSpace(parsed.Name),
		Description: strings.Join(strings.Fields(parsed.Description), " "),
		Group:       group,
		Path:        path,
	}
	if skill.Name == "" {
		skill.Name = dirName
	}
	return skill
}

// splitFrontmatter separates the YAML frontmatter (between the leading "---"
// lines) from the markdown body. Without frontmatter it returns the whole
// content as body.
func splitFrontmatter(content string) (string, string) {
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	hasFrontmatter := strings.HasPrefix(normalized, "---\n")
	if !hasFrontmatter {
		return "", normalized
	}
	rest := normalized[len("---\n"):]
	frontmatter, body, found := strings.Cut(rest, "\n---")
	if !found {
		return "", normalized
	}
	return frontmatter, strings.TrimPrefix(body, "\n")
}
