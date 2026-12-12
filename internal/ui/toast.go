//go:build windows

package ui

import (
	"fmt"
	"log"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/win"
)

const toastDuration = 5 * time.Second

// notifyLowBattery shows the battery warning. It is called from the scan
// goroutine, so the window itself is built on the UI thread.
func (a *App) notifyLowBattery(deviceName string, battery int) {
	message := fmt.Sprintf("%s is at %d%%", deviceName, battery)
	a.mw.Synchronize(func() { a.showToast("Battery Low", message) })
}

func (a *App) showToast(title, message string) {
	dlg, err := walk.NewDialog(nil) // unowned, see buildDevices in dialogs.go
	if err != nil {
		log.Printf("create notification: %v", err)
		return
	}

	dlg.SetTitle(title)
	if bg, err := walk.NewSolidColorBrush(walk.RGB(0x2d, 0x2d, 0x2d)); err != nil {
		log.Printf("notification brush: %v", err)
	} else {
		dlg.SetBackground(bg)
	}

	vbox := walk.NewVBoxLayout()
	if err := dlg.SetLayout(vbox); err != nil {
		log.Printf("notification layout: %v", err)
	}

	if l, err := walk.NewLabel(dlg); err == nil {
		_ = l.SetText(title)
		_ = l.SetTextAlignment(walk.AlignCenter)
		l.SetTextColor(walk.RGB(0xff, 0x6b, 0x6b))
		if f, err := walk.NewFont("Arial", 11, walk.FontBold); err == nil {
			l.SetFont(f)
		}
	}
	if l, err := walk.NewLabel(dlg); err == nil {
		_ = l.SetText(message)
		_ = l.SetTextAlignment(walk.AlignCenter)
		l.SetTextColor(walk.RGB(0xff, 0xff, 0xff))
		if f, err := walk.NewFont("Arial", 10, 0); err == nil {
			l.SetFont(f)
		}
	}
	addVSpacer(vbox, dlg)

	dlg.Show()

	hwnd := dlg.Handle()
	style := win.GetWindowLong(hwnd, win.GWL_STYLE)
	win.SetWindowLong(hwnd, win.GWL_STYLE, style&^(win.WS_CAPTION|win.WS_THICKFRAME))

	screenW := win.GetSystemMetrics(win.SM_CXSCREEN)
	screenH := win.GetSystemMetrics(win.SM_CYSCREEN)
	bounds := walk.Rectangle{
		X:      int(screenW) - 370,
		Y:      int(screenH) - 180,
		Width:  350,
		Height: 120,
	}
	_ = dlg.SetBoundsPixels(bounds)
	win.SetWindowPos(hwnd, win.HWND_TOPMOST,
		int32(bounds.X), int32(bounds.Y), int32(bounds.Width), int32(bounds.Height),
		win.SWP_FRAMECHANGED|win.SWP_SHOWWINDOW)

	go func() {
		time.Sleep(toastDuration)
		a.mw.Synchronize(func() { dlg.Close(0) })
	}()
}
