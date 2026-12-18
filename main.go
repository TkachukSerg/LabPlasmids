package labplasmids

import (
	"fmt"
	"os"
	"path/filepath"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	plasmids "lab-plasmids/internal/plasmids"
)

const (
	pageTitle         = "Lab Plasmids"
	defaultDBFileName = "plasmids.db"
	numColumns        = 9
)

// DefaultDBPath returns the location for the application's persistent database.
func DefaultDBPath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find user config directory: %w", err)
	}
	return defaultDBPath(configDir)
}

func defaultDBPath(configDir string) (string, error) {
	dir := filepath.Join(configDir, "lab-plasmids")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create database directory: %w", err)
	}
	return filepath.Join(dir, defaultDBFileName), nil
}

type viewState struct {
	search plasmids.SearchOptions
	sortBy string
	asc    bool
}

func RunApp(dbPath string) error {
	var err error
	if dbPath == "" {
		dbPath, err = DefaultDBPath()
		if err != nil {
			return err
		}
	}
	store, err := plasmids.NewStore(dbPath)
	if err != nil {
		return fmt.Errorf("open DB: %w", err)
	}
	a := app.NewWithID("lab-plasmids-fyne")
	a.SetIcon(resourceLabresearchPng)
	w := a.NewWindow(pageTitle)
	w.Resize(fyne.NewSize(1400, 950))
	w.SetIcon(resourceLabresearchPng)

	mw := newMainWindow(w, store)
	w.SetCloseIntercept(mw.confirmExit)
	w.SetContent(mw.content())
	mw.reload()
	mw.bindShortcuts()
	w.SetMainMenu(mw.mainMenu())
	w.ShowAndRun()
	// Workers never wait for UI callbacks. Cancel and join them before closing
	// SQLite, including when the application exits without the window intercept.
	mw.tasks.stopUI()
	mw.tasks.wait()
	if err := store.Close(); err != nil {
		return fmt.Errorf("close DB: %w", err)
	}
	return nil
}
