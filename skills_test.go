package main

import (
	"os"
	"path/filepath"
	"testing"
)

func writeSkill(t *testing.T, dir string, name string, content string) {
	t.Helper()
	skillDir := filepath.Join(dir, name)
	err := os.MkdirAll(skillDir, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	err = os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(content), 0o644)
	if err != nil {
		t.Fatal(err)
	}
}

func TestDiscoverSkills(t *testing.T) {
	configDir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", configDir)
	globalDir := filepath.Join(configDir, "skills")

	writeSkill(t, globalDir, "zeta", "---\nname: zeta\ndescription: >\n  descrizione\n  su più righe\n---\n# Zeta\n")
	writeSkill(t, globalDir, "alfa-dir", "---\nname: alfa\ndescription: \"con: due punti\"\n---\ncorpo\n")
	writeSkill(t, globalDir, "no-frontmatter", "# solo markdown\n")
	// synced skills live one level deeper and must be ignored
	writeSkill(t, filepath.Join(globalDir, "synced", "bucket"), "pdf", "---\nname: pdf\n---\n")

	projectDir := t.TempDir()
	writeSkill(t, filepath.Join(projectDir, ".claude", "skills"), "deploy", "---\nname: deploy\ndescription: rilascio\n---\n")

	skills := discoverSkills([]Project{{Name: "api-go", Path: projectDir}})

	expected := []Skill{
		{Name: "alfa", Description: "con: due punti", Group: globalSkillsGroup},
		{Name: "no-frontmatter", Description: "", Group: globalSkillsGroup},
		{Name: "zeta", Description: "descrizione su più righe", Group: globalSkillsGroup},
		{Name: "deploy", Description: "rilascio", Group: "api-go"},
	}
	skillCount := len(skills)
	expectedCount := len(expected)
	if skillCount != expectedCount {
		t.Fatalf("got %d skills: %+v", skillCount, skills)
	}
	for i, want := range expected {
		got := skills[i]
		got.Path = ""
		if got != want {
			t.Errorf("skill %d: got %+v, want %+v", i, got, want)
		}
	}
}

func TestSplitFrontmatter(t *testing.T) {
	frontmatter, body := splitFrontmatter("---\r\nname: x\r\n---\r\n# Titolo\r\n")
	if frontmatter != "name: x" || body != "# Titolo\n" {
		t.Fatalf("got frontmatter %q, body %q", frontmatter, body)
	}
	frontmatter, body = splitFrontmatter("# senza frontmatter\n")
	if frontmatter != "" || body != "# senza frontmatter\n" {
		t.Fatalf("got frontmatter %q, body %q", frontmatter, body)
	}
}
