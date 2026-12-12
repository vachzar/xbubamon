//go:build windows

// Command xbubamon shows the battery level of paired Bluetooth audio devices as
// a tray icon.
package main

import (
	_ "embed"
	"log"
	"os"
	"path/filepath"

	"github.com/lxn/walk"

	"github.com/vachzar/xbubamon/internal/settings"
	"github.com/vachzar/xbubamon/internal/ui"
)

//go:embed logo.png
var logo []byte

func main() {
	settingsPath, err := settings.Path()
	if err != nil {
		log.Fatalf("resolve settings path: %v", err)
	}
	useLogFile(settingsPath)

	store := settings.Load(settingsPath)

	mw, err := walk.NewMainWindow()
	if err != nil {
		log.Fatalf("create hidden window: %v", err)
	}
	// The tray icon lives on this window, and walk's message loop ends as soon as
	// the window is disposed. Nothing of it is ever shown, so a close request can
	// only be a mistake; Quit exits through walk.App().Exit instead.
	mw.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		*canceled = true
	})

	if _, err := ui.New(mw, store, logo); err != nil {
		log.Fatalf("start tray icon: %v", err)
	}

	mw.Run()
}

// useLogFile redirects the log next to the settings file, because a GUI
// subsystem binary has no console to write to.
func useLogFile(settingsPath string) {
	dir := filepath.Dir(settingsPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "xbubamon.log"), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return
	}
	log.SetOutput(f)
	log.SetFlags(log.LstdFlags)
}
