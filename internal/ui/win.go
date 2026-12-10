//go:build windows

package ui

import "github.com/lxn/win"

// setForeground raises a window that was shown with the hidden tray host as its
// owner, which Windows otherwise refuses to activate.
func setForeground(h win.HWND) {
	win.SetWindowPos(h, win.HWND_TOP, 0, 0, 0, 0, win.SWP_NOSIZE|win.SWP_NOMOVE)
	win.SetForegroundWindow(h)
}
