package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDiscoverProjects(t *testing.T) {
	root := t.TempDir()
	dirs := []string{
		"api-go/.git",
		"plain-folder",
		"misc/personal/grocy/.git",
		"misc/app-ios/.git",
		"misc/app-ios/nested/.git", // inside a repo: ignored
		".hidden/.git",
		"_Archive/old/.git",
	}
	for _, dir := range dirs {
		err := os.MkdirAll(filepath.Join(root, dir), 0o755)
		if err != nil {
			t.Fatal(err)
		}
	}

	projects, err := discoverProjects(root)
	if err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, project := range projects {
		names = append(names, project.Name)
	}
	expected := []string{"api-go", "misc/app-ios", "misc/personal/grocy", "plain-folder"}
	equal := reflect.DeepEqual(names, expected)
	if !equal {
		t.Fatalf("got %v, want %v", names, expected)
	}
}
