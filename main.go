package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, "errore:", err)
		os.Exit(1)
	}
}

func envOrDefault(name string, fallback string) string {
	value := os.Getenv(name)
	if value == "" {
		return fallback
	}
	return value
}

func run() error {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	configDir, err := defaultConfigDir()
	if err != nil {
		return err
	}

	root := flag.String("root", envOrDefault("CLAUDE_SESSIONS_ROOT", filepath.Join(homeDir, "Projects")), "cartella che contiene i progetti")
	storePath := flag.String("store", filepath.Join(configDir, "sessions.json"), "file JSON dove salvare le sessioni")
	scratchDir := flag.String("scratch-dir", envOrDefault("CLAUDE_SESSIONS_SCRATCH_DIR", filepath.Join(configDir, "misc")), "cartella di lavoro delle sessioni Scratch Misc")
	scratch3bMeteoDir := flag.String("scratch-3bmeteo-dir", envOrDefault("CLAUDE_SESSIONS_SCRATCH_3BMETEO_DIR", filepath.Join(configDir, "3bmeteo")), "cartella di lavoro delle sessioni Scratch 3Bmeteo")
	claudeBin := flag.String("claude", envOrDefault("CLAUDE_BIN", "claude"), "eseguibile di Claude Code")
	openSessionID := flag.String("open", "", "apre subito la sessione con questo id")
	closeOnExit := flag.Bool("close-on-exit", false, "con -open: esce quando si chiude claude invece di tornare alla lista")
	returnTTY := flag.String("return-tty", "", "con -close-on-exit: tty della tab da portare in primo piano all'uscita")
	restore := flag.Bool("restore", false, "riapre in nuove tab le sessioni aperte prima dello spegnimento")
	flag.Parse()

	resolvedClaudeBin, err := exec.LookPath(*claudeBin)
	if err != nil {
		return fmt.Errorf("claude non trovato (%s): %w", *claudeBin, err)
	}

	scratchProjects := []Project{
		{Name: "Scratch 3Bmeteo", Path: *scratch3bMeteoDir},
		{Name: "Scratch Misc", Path: *scratchDir},
	}
	for _, scratch := range scratchProjects {
		err = os.MkdirAll(scratch.Path, 0o755)
		if err != nil {
			return fmt.Errorf("creazione cartella scratch %s: %w", scratch.Path, err)
		}
	}

	store, err := openStore(*storePath)
	if err != nil {
		return err
	}

	projects, err := discoverProjects(*root)
	if err != nil {
		return fmt.Errorf("lettura progetti in %s: %w", *root, err)
	}

	selfPath, err := os.Executable()
	if err != nil {
		return err
	}

	config := appConfig{
		store:           store,
		projects:        projects,
		scratchProjects: scratchProjects,
		claudeBin:       resolvedClaudeBin,
		selfPath:        selfPath,
		baseArgs:        []string{"-root", *root, "-store", *storePath, "-scratch-dir", *scratchDir, "-scratch-3bmeteo-dir", *scratch3bMeteoDir, "-claude", resolvedClaudeBin},
		openSessionID:   *openSessionID,
		closeOnExit:     *closeOnExit,
		returnTTY:       *returnTTY,
		ownTTY:          currentTTY(),
		restore:         *restore,
	}
	watchTermination()
	program := tea.NewProgram(newModel(config), tea.WithAltScreen())
	_, err = program.Run()
	return err
}
