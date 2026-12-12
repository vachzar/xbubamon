//go:build windows

package ui

import (
	"log"
	"os"
	"sync"

	"github.com/lxn/walk"
)

// windowIconEdge is the edge length of the icon used in title bars and taskbar
// buttons, in 1/96 inch units.
const windowIconEdge = 32

var (
	windowIconOnce sync.Once
	windowIconVal  *walk.Icon
)

// windowIcon loads the icon resource of our own executable once.
func windowIcon() *walk.Icon {
	windowIconOnce.Do(func() {
		exe, err := os.Executable()
		if err != nil {
			log.Printf("locate executable for icon: %v", err)
			return
		}

		ic, err := walk.NewIconExtractedFromFileWithSize(exe, 0, windowIconEdge)
		if err != nil {
			log.Printf("load window icon: %v", err)
			return
		}

		windowIconVal = ic
	})

	return windowIconVal
}

// setWindowIcon puts the application icon on w. Without an explicit WM_SETICON
// Windows draws its generic placeholder in the title bar and taskbar button,
// which is why every window we open calls this.
func setWindowIcon(w walk.Form) {
	ic := windowIcon()
	if ic == nil {
		return
	}

	if err := w.SetIcon(ic); err != nil {
		log.Printf("set window icon: %v", err)
	}
}
