//go:build windows

package ui

import (
	"bytes"
	"fmt"
	"image/png"
	"log"
	"strings"
	"sync/atomic"

	"github.com/lxn/walk"

	"github.com/vachzar/xbubamon/internal/bt"
)

var grayText = walk.RGB(0x88, 0x88, 0x88)

// addHSpacer appends a greedy horizontal spacer so the following widgets end up
// aligned to the far edge of a box layout.
func addHSpacer(layout *walk.BoxLayout, parent walk.Container) {
	if sp, err := walk.NewHSpacer(parent); err == nil {
		_ = layout.SetStretchFactor(sp, 1)
	}
}

func addVSpacer(layout *walk.BoxLayout, parent walk.Container) {
	if sp, err := walk.NewVSpacer(parent); err == nil {
		_ = layout.SetStretchFactor(sp, 1)
	}
}

// deviceRow is one selectable line in the settings window.
type deviceRow struct {
	name string
	box  *walk.CheckBox
}

// showInfo lists the devices of the last scan.
func (a *App) showInfo() {
	a.stateMu.Lock()
	devices := append([]bt.Device(nil), a.devices...)
	a.stateMu.Unlock()

	lines := []string{"=== " + AppName + " ===", ""}
	if len(devices) == 0 {
		lines = append(lines, "No devices found")
	} else {
		lines = append(lines, "Connected Devices:", "")
		for _, d := range devices {
			battery := "N/A"
			if d.Battery != nil {
				battery = fmt.Sprintf("%d%%", *d.Battery)
			}
			lines = append(lines, fmt.Sprintf("  %s: %s", d.Name, battery))
		}
	}
	lines = append(lines, "", Copyright)
	text := strings.Join(lines, "\n")

	if !a.acquireDialog("info") {
		return
	}
	a.mw.Synchronize(func() { a.buildInfo(text) })
}

func (a *App) buildInfo(text string) {
	// Popups are created without an owner on purpose. walk re-enables and shows
	// the owner when a dialog closes, and the owner here would be the hidden
	// message-loop host: showing it gives the user a blank window whose close
	// button kills the message loop and with it the tray icon.
	dlg, err := walk.NewDialog(nil)
	if err != nil {
		log.Printf("create info window: %v", err)
		a.releaseDialog("info")
		return
	}
	dlg.SetTitle(AppName + " - Info")
	dlg.SetSize(walk.Size{Width: 560, Height: 380})
	dlg.Closing().Attach(func(*bool, walk.CloseReason) { a.releaseDialog("info") })

	vbox := walk.NewVBoxLayout()
	if err := dlg.SetLayout(vbox); err != nil {
		log.Printf("info layout: %v", err)
	}

	if edit, err := walk.NewTextEdit(dlg); err != nil {
		log.Printf("info text: %v", err)
	} else {
		_ = edit.SetReadOnly(true)
		_ = edit.SetText(text)
		if f, err := walk.NewFont("Consolas", 10, 0); err == nil {
			edit.SetFont(f)
		}
		_ = vbox.SetStretchFactor(edit, 1)
	}

	if buttons, err := walk.NewComposite(dlg); err != nil {
		log.Printf("info buttons: %v", err)
	} else {
		hbox := walk.NewHBoxLayout()
		_ = buttons.SetLayout(hbox)
		addHSpacer(hbox, buttons)
		if closeBtn, err := walk.NewPushButton(buttons); err == nil {
			closeBtn.SetText("Close")
			closeBtn.Clicked().Attach(func() { dlg.Close(0) })
		}
	}

	dlg.Show()
	foreground(dlg)
}

// showAbout shows the version, logo and copyright.
func (a *App) showAbout() {
	if !a.acquireDialog("about") {
		return
	}
	a.mw.Synchronize(a.buildAbout)
}

func (a *App) buildAbout() {
	dlg, err := walk.NewDialogWithFixedSize(nil) // unowned, see buildInfo
	if err != nil {
		log.Printf("create about window: %v", err)
		a.releaseDialog("about")
		return
	}
	dlg.SetTitle("About")
	dlg.SetSize(walk.Size{Width: 300, Height: 250})
	dlg.Closing().Attach(func(*bool, walk.CloseReason) { a.releaseDialog("about") })

	if err := dlg.SetLayout(walk.NewVBoxLayout()); err != nil {
		log.Printf("about layout: %v", err)
	}

	if bmp := a.logoBitmap(); bmp != nil {
		if iv, err := walk.NewImageView(dlg); err == nil {
			_ = iv.SetImage(bmp)
			iv.SetMode(walk.ImageViewModeIdeal)
			_ = iv.SetMinMaxSize(walk.Size{Width: 128, Height: 128}, walk.Size{Width: 128, Height: 128})
		}
	}

	if l, err := walk.NewLabel(dlg); err == nil {
		_ = l.SetText(AppName)
		_ = l.SetTextAlignment(walk.AlignCenter)
		if f, err := walk.NewFont("Arial", 14, walk.FontBold); err == nil {
			l.SetFont(f)
		}
	}
	if l, err := walk.NewLabel(dlg); err == nil {
		_ = l.SetText("Bluetooth Battery Monitor")
		_ = l.SetTextAlignment(walk.AlignCenter)
	}
	if l, err := walk.NewLabel(dlg); err == nil {
		_ = l.SetText(Copyright)
		_ = l.SetTextAlignment(walk.AlignCenter)
		l.SetTextColor(grayText)
		if f, err := walk.NewFont("Arial", 9, walk.FontItalic); err == nil {
			l.SetFont(f)
		}
	}

	if buttons, err := walk.NewComposite(dlg); err != nil {
		log.Printf("about buttons: %v", err)
	} else {
		hbox := walk.NewHBoxLayout()
		_ = buttons.SetLayout(hbox)
		addHSpacer(hbox, buttons)
		if closeBtn, err := walk.NewPushButton(buttons); err == nil {
			closeBtn.SetText("Close")
			closeBtn.Clicked().Attach(func() { dlg.Close(0) })
		}
	}

	dlg.Show()
	foreground(dlg)
}

func (a *App) logoBitmap() walk.Image {
	if len(a.logo) == 0 {
		return nil
	}
	img, err := png.Decode(bytes.NewReader(a.logo))
	if err != nil {
		log.Printf("decode logo: %v", err)
		return nil
	}
	src, err := walk.NewBitmapFromImage(img)
	if err != nil {
		log.Printf("convert logo: %v", err)
		return nil
	}
	bmp, err := walk.NewBitmapFromImageWithSize(src, walk.Size{Width: 128, Height: 128})
	if err != nil {
		log.Printf("scale logo: %v", err)
		return nil
	}
	return bmp
}

// showSettings lets the user pick which devices the tray icon reflects.
func (a *App) showSettings() {
	if !a.acquireDialog("settings") {
		return
	}
	a.mw.Synchronize(a.buildSettings)
}

func (a *App) buildSettings() {
	dlg, err := walk.NewDialog(nil) // unowned, see buildInfo
	if err != nil {
		log.Printf("create settings window: %v", err)
		a.releaseDialog("settings")
		return
	}

	var closed atomic.Bool
	dlg.SetTitle("Settings - " + AppName)
	dlg.SetSize(walk.Size{Width: 450, Height: 400})

	vbox := walk.NewVBoxLayout()
	if err := dlg.SetLayout(vbox); err != nil {
		log.Printf("settings layout: %v", err)
	}

	dlg.Closing().Attach(func(*bool, walk.CloseReason) {
		closed.Store(true)
		a.releaseDialog("settings")
	})

	if l, err := walk.NewLabel(dlg); err == nil {
		_ = l.SetText("Device Selection")
		if f, err := walk.NewFont("Arial", 12, walk.FontBold); err == nil {
			l.SetFont(f)
		}
	}

	var loading *walk.Label
	if l, err := walk.NewLabel(dlg); err == nil {
		loading = l
		_ = l.SetText("Scanning Bluetooth devices...")
		l.SetTextColor(grayText)
	}

	var showAll *walk.CheckBox
	var counter *walk.Label
	if top, err := walk.NewComposite(dlg); err != nil {
		log.Printf("settings toolbar: %v", err)
	} else {
		hbox := walk.NewHBoxLayout()
		_ = top.SetLayout(hbox)
		if cb, err := walk.NewCheckBox(top); err == nil {
			showAll = cb
			cb.SetText("Show disconnected devices")
		}
		addHSpacer(hbox, top)
		if l, err := walk.NewLabel(top); err == nil {
			counter = l
			_ = l.SetTextAlignment(walk.AlignFar)
			l.SetTextColor(grayText)
		}
	}

	var sv *walk.ScrollView
	if v, err := walk.NewScrollView(dlg); err != nil {
		log.Printf("settings list: %v", err)
	} else {
		sv = v
		sv.SetScrollbars(false, true)
		if err := sv.SetMinMaxSize(
			walk.Size{Width: 540, Height: 200},
			walk.Size{Width: 16777215, Height: 16777215},
		); err != nil {
			log.Printf("settings list size: %v", err)
		}
		if err := sv.SetAlignment(walk.AlignHNearVNear); err != nil {
			log.Printf("settings list alignment: %v", err)
		}
		if err := sv.SetLayout(walk.NewVBoxLayout()); err != nil {
			log.Printf("settings list layout: %v", err)
		}
		_ = vbox.SetStretchFactor(sv, 1)
	}

	if l, err := walk.NewLabel(dlg); err == nil {
		_ = l.SetText("Notifications")
		if f, err := walk.NewFont("Arial", 12, walk.FontBold); err == nil {
			l.SetFont(f)
		}
	}

	var notifyBox *walk.CheckBox
	if cb, err := walk.NewCheckBox(dlg); err == nil {
		notifyBox = cb
		cb.SetText("Show low battery notifications")
		cb.SetChecked(a.settings.NotificationsEnabled())
	}

	var saveBtn *walk.PushButton
	if buttons, err := walk.NewComposite(dlg); err != nil {
		log.Printf("settings buttons: %v", err)
	} else {
		hbox := walk.NewHBoxLayout()
		_ = buttons.SetLayout(hbox)
		addHSpacer(hbox, buttons)
		if b, err := walk.NewPushButton(buttons); err == nil {
			saveBtn = b
			b.SetText("&Save")
		}
		if cancel, err := walk.NewPushButton(buttons); err == nil {
			cancel.SetText("Cancel")
			cancel.Clicked().Attach(func() { dlg.Close(0) })
		}
	}

	// checked mirrors the user's selection. Keeping entries for devices that are
	// filtered out of the list stops them from being dropped on save.
	checked := make(map[string]bool)
	for _, name := range a.settings.VisibleDevices() {
		checked[name] = true
	}

	var (
		all  []bt.Device
		rows []deviceRow
	)

	rebuild := func() {
		if sv == nil {
			return
		}

		shown := all
		if showAll == nil || !showAll.Checked() {
			shown = make([]bt.Device, 0, len(all))
			for _, d := range all {
				if d.Connected {
					shown = append(shown, d)
				}
			}
		}

		sv.SetSuspended(true)
		defer sv.SetSuspended(false)
		_ = sv.Children().Clear()
		rows = rows[:0]

		if len(shown) == 0 {
			if l, err := walk.NewLabel(sv); err == nil {
				_ = l.SetText("No connected devices found. Toggle to see all.")
				l.SetTextColor(grayText)
			}
			return
		}

		for _, d := range shown {
			name := d.Name
			row, err := walk.NewComposite(sv)
			if err != nil {
				log.Printf("settings row: %v", err)
				continue
			}
			hbox := walk.NewHBoxLayout()
			_ = row.SetLayout(hbox)

			status := "\u25cb"
			color := grayText
			if d.Connected {
				status = "\u25cf"
				color = walk.RGB(0x4C, 0xAF, 0x50)
			}
			if l, err := walk.NewLabel(row); err != nil {
				log.Printf("settings device status: %v", err)
			} else {
				_ = l.SetText(status)
				l.SetTextColor(color)
			}

			box, err := walk.NewCheckBox(row)
			if err != nil {
				log.Printf("settings checkbox: %v", err)
				continue
			}
			text := name
			if d.Battery != nil {
				text = fmt.Sprintf("%s (%d%%)", name, *d.Battery)
			}
			box.SetText(text)
			box.SetChecked(checked[name])
			box.Clicked().Attach(func() { checked[name] = box.Checked() })
			if err := hbox.SetStretchFactor(box, 1); err != nil {
				log.Printf("settings checkbox layout: %v", err)
			}
			rows = append(rows, deviceRow{name: name, box: box})
		}
	}

	if showAll != nil {
		showAll.Clicked().Attach(rebuild)
	}

	if saveBtn != nil {
		saveBtn.Clicked().Attach(func() {
			selected := make([]string, 0, len(checked))
			for name, on := range checked {
				if on {
					selected = append(selected, name)
				}
			}
			if err := a.settings.SetVisibleDevices(selected); err != nil {
				log.Printf("save visible devices: %v", err)
			}
			if notifyBox != nil {
				if err := a.settings.SetNotificationsEnabled(notifyBox.Checked()); err != nil {
					log.Printf("save notifications setting: %v", err)
				}
			}
			dlg.Close(0)
			a.Refresh()
		})
	}

	dlg.Show()
	if err := dlg.SetSizePixels(walk.Size{Width: 600, Height: 500}); err != nil {
		log.Printf("settings window size: %v", err)
	}
	foreground(dlg)

	go func() {
		devices, err := bt.ScanAll()
		if err != nil {
			log.Printf("scan all devices: %v", err)
		}
		if closed.Load() {
			return
		}
		a.mw.Synchronize(func() {
			if closed.Load() {
				return
			}
			all = devices
			if loading != nil {
				_ = loading.SetText("")
			}
			if counter != nil {
				_ = counter.SetText(fmt.Sprintf("Found %d devices", len(devices)))
			}
			rebuild()
		})
	}()
}
