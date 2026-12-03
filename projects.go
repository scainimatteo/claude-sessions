package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Project is a directory under the projects root where sessions can be opened.
type Project struct {
	Name string // path relative to the root, e.g. "api-go" or "misc/personal/grocy"
	Path string // absolute path
}

const maxProjectDepth = 3

// discoverProjects lists the top-level directories of root. A top-level
// directory that is not a git repository but contains repositories (e.g. a
// "misc" folder) is replaced by the repositories found inside it.
func discoverProjects(root string) ([]Project, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}

	var projects []Project
	for _, entry := range entries {
		dirPath := filepath.Join(root, entry.Name())
		visible := isVisibleDir(dirPath, entry.Name())
		if !visible {
			continue
		}

		repo := isGitRepo(dirPath)
		if repo {
			projects = append(projects, newProject(root, dirPath))
			continue
		}

		nested := findNestedRepos(root, dirPath, 2)
		nestedCount := len(nested)
		if nestedCount == 0 {
			projects = append(projects, newProject(root, dirPath))
			continue
		}
		projects = append(projects, nested...)
	}

	sort.Slice(projects, func(i, j int) bool {
		return strings.ToLower(projects[i].Name) < strings.ToLower(projects[j].Name)
	})
	return projects, nil
}

func findNestedRepos(root string, dirPath string, depth int) []Project {
	if depth > maxProjectDepth {
		return nil
	}

	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil
	}

	var projects []Project
	for _, entry := range entries {
		childPath := filepath.Join(dirPath, entry.Name())
		visible := isVisibleDir(childPath, entry.Name())
		if !visible {
			continue
		}

		repo := isGitRepo(childPath)
		if repo {
			projects = append(projects, newProject(root, childPath))
			continue
		}
		projects = append(projects, findNestedRepos(root, childPath, depth+1)...)
	}
	return projects
}

func newProject(root string, dirPath string) Project {
	name, err := filepath.Rel(root, dirPath)
	if err != nil {
		name = filepath.Base(dirPath)
	}
	return Project{Name: name, Path: dirPath}
}

func isVisibleDir(path string, name string) bool {
	hidden := strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
	if hidden {
		return false
	}
	info, err := os.Stat(path) // follows symlinks
	if err != nil {
		return false
	}
	return info.IsDir()
}

func isGitRepo(path string) bool {
	_, err := os.Stat(filepath.Join(path, ".git"))
	return err == nil
}
