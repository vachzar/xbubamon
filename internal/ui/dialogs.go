//go:build windows

package ui

import (
	"bytes"
	"fmt"
	"image/png"
	"log"
	"strings"
	"sync/atomic"
	"time"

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

// addCloseRow appends a right aligned Close button that closes dlg. The simple
// message windows would otherwise each rebuild the same button row.
func addCloseRow(dlg *walk.Dialog) {
	buttons, err := walk.NewComposite(dlg)
	if err != nil {
		log.Printf("dialog buttons: %v", err)
		return
	}

	hbox := walk.NewHBoxLayout()
	if err := buttons.SetLayout(hbox); err != nil {
		log.Printf("dialog buttons layout: %v", err)
		return
	}
	addHSpacer(hbox, buttons)

	closeBtn, err := walk.NewPushButton(buttons)
	if err != nil {
		log.Printf("dialog close button: %v", err)
		return
	}
	closeBtn.SetText("Close")
	closeBtn.Clicked().Attach(func() { dlg.Close(0) })
}

// setDialogMinSize makes a dialog at least size big, in 1/96 inch units.
//
// It has to happen before the window is shown: walk's Dialog.Show ignores a
// size set with SetSize and instead sizes the window from the minimum size hint
// of its layout, which for a lone text edit or a small stack of labels is only
// a fraction of what the content needs. Raising the minimum is what keeps the
// window readable, and it also stops the user from shrinking it back down.
func setDialogMinSize(dlg *walk.Dialog, size walk.Size) {
	if err := dlg.SetMinMaxSize(size, walk.Size{}); err != nil {
		log.Printf("set window minimum size: %v", err)
	}
}

// deviceTableModel feeds the device table of the settings window. Its checked
// rows are the devices whose battery the tray icon may show.
type deviceTableModel struct {
	walk.TableModelBase

	devices []bt.Device
	checked map[string]bool
}

func (m *deviceTableModel) RowCount() int {
	return len(m.devices)
}

func (m *deviceTableModel) Value(row, col int) interface{} {
	d := m.devices[row]
	switch col {
	case 0:
		return d.Name
	case 1:
		if d.Battery != nil {
			return fmt.Sprintf("%d%%", *d.Battery)
		}
		return "N/A"
	default:
		if d.Connected {
			return "Connected"
		}
		return "Disconnected"
	}
}

func (m *deviceTableModel) Checked(row int) bool {
	return m.checked[m.devices[row].Name]
}

func (m *deviceTableModel) SetChecked(row int, checked bool) error {
	m.checked[m.devices[row].Name] = checked
	return nil
}

// showDevices opens the report of the devices found by the last scan.
func (a *App) showDevices() {
	a.stateMu.Lock()
	devices := append([]bt.Device(nil), a.devices...)
	updated := a.lastScan
	a.stateMu.Unlock()

	if !a.acquireDialog("devices") {
		return
	}
	a.mw.Synchronize(func() { a.buildDevices(deviceReport(devices, updated)) })
}

// deviceReport lists the devices and their battery level. It deliberately holds
// no application identity: that belongs to the about window.
func deviceReport(devices []bt.Device, updated time.Time) string {
	if len(devices) == 0 {
		return "No devices found."
	}

	noun := "devices"
	if len(devices) == 1 {
		noun = "device"
	}
	header := fmt.Sprintf("%d %s", len(devices), noun)
	if !updated.IsZero() {
		header += ", updated " + updated.Format("15:04:05")
	}

	lines := []string{header, ""}
	for _, d := range devices {
		level := "N/A"
		if d.Battery != nil {
			level = fmt.Sprintf("%d%%", *d.Battery)
		}
		line := fmt.Sprintf("  %s: %s", d.Name, level)
		if !d.Connected {
			line += "  (not connected)"
		}
		lines = append(lines, line)
	}

	// A Windows edit control only starts a new line at a CR LF pair; a lone LF
	// is swallowed, which would flatten the report into one paragraph.
	return strings.Join(lines, "\r\n")
}

func (a *App) buildDevices(report string) {
	// Popups are created without an owner on purpose. walk re-enables and shows
	// the owner when a dialog closes, and the owner here would be the hidden
	// message-loop host: showing it gives the user a blank window whose close
	// button kills the message loop and with it the tray icon.
	dlg, err := walk.NewDialog(nil)
	if err != nil {
		log.Printf("create devices window: %v", err)
		a.releaseDialog("devices")
		return
	}
	dlg.SetTitle("Devices - " + AppName)
	setWindowIcon(dlg)
	setDialogMinSize(dlg, walk.Size{Width: 560, Height: 420})
	dlg.Closing().Attach(func(*bool, walk.CloseReason) { a.releaseDialog("devices") })

	vbox := walk.NewVBoxLayout()
	if err := dlg.SetLayout(vbox); err != nil {
		log.Printf("devices layout: %v", err)
	}

	if edit, err := walk.NewTextEdit(dlg); err != nil {
		log.Printf("devices text: %v", err)
	} else {
		_ = edit.SetReadOnly(true)
		_ = edit.SetText(report)
		if f, err := walk.NewFont("Consolas", 10, 0); err == nil {
			edit.SetFont(f)
		}
		_ = vbox.SetStretchFactor(edit, 1)
	}

	addCloseRow(dlg)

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
	dlg, err := walk.NewDialogWithFixedSize(nil) // unowned, see buildDevices
	if err != nil {
		log.Printf("create about window: %v", err)
		a.releaseDialog("about")
		return
	}
	dlg.SetTitle("About")
	setWindowIcon(dlg)
	setDialogMinSize(dlg, walk.Size{Width: 360, Height: 360})
	dlg.Closing().Attach(func(*bool, walk.CloseReason) { a.releaseDialog("about") })

	vbox := walk.NewVBoxLayout()
	if err := dlg.SetLayout(vbox); err != nil {
		log.Printf("about layout: %v", err)
	}

	// The logo is pre-scaled instead of being handed to the image view at its
	// original 400x400 pixels: in ideal mode the view draws the image at its
	// natural size, so the full size logo used to be cropped to its top left
	// corner.
	const logoEdge = 160
	if bmp := a.logoBitmap(logoEdge); bmp != nil {
		if iv, err := walk.NewImageView(dlg); err == nil {
			_ = iv.SetImage(bmp)
			iv.SetMode(walk.ImageViewModeIdeal)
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

	addVSpacer(vbox, dlg)

	addCloseRow(dlg)

	dlg.Show()
	foreground(dlg)
}

// logoBitmap decodes the embedded logo and returns it scaled to an edge of
// edge96dpi 1/96 inch units. The bitmap is rendered at device resolution so it
// stays sharp on scaled displays; walk draws it back at its 96 DPI size.
func (a *App) logoBitmap(edge96dpi int) *walk.Bitmap {
	if len(a.logo) == 0 {
		return nil
	}
	img, err := png.Decode(bytes.NewReader(a.logo))
	if err != nil {
		log.Printf("decode logo: %v", err)
		return nil
	}
	dpi := a.mw.DPI()
	pixels := walk.SizeFrom96DPI(walk.Size{Width: edge96dpi, Height: edge96dpi}, dpi)

	src, err := walk.NewBitmapFromImage(img)
	if err != nil {
		log.Printf("convert logo: %v", err)
		return nil
	}
	defer src.Dispose()

	bmp, err := walk.NewBitmapWithTransparentPixelsForDPI(pixels, dpi)
	if err != nil {
		log.Printf("allocate logo: %v", err)
		return nil
	}

	canvas, err := walk.NewCanvasFromImage(bmp)
	if err != nil {
		log.Printf("draw logo canvas: %v", err)
		bmp.Dispose()
		return nil
	}
	defer canvas.Dispose()

	if err := canvas.DrawImageStretchedPixels(src, walk.Rectangle{
		Width:  pixels.Width,
		Height: pixels.Height,
	}); err != nil {
		log.Printf("scale logo: %v", err)
		bmp.Dispose()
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
	dlg, err := walk.NewDialog(nil) // unowned, see buildDevices
	if err != nil {
		log.Printf("create settings window: %v", err)
		a.releaseDialog("settings")
		return
	}

	var closed atomic.Bool
	dlg.SetTitle("Settings - " + AppName)
	setWindowIcon(dlg)
	setDialogMinSize(dlg, walk.Size{Width: 600, Height: 500})

	vbox := walk.NewVBoxLayout()
	// Left align the plain widgets: box layouts center anything that cannot
	// grow, which left the notification check box floating in the middle.
	if err := vbox.SetAlignment(walk.AlignHNearVNear); err != nil {
		log.Printf("settings alignment: %v", err)
	}
	if err := dlg.SetLayout(vbox); err != nil {
		log.Printf("settings layout: %v", err)
	}

	dlg.Closing().Attach(func(*bool, walk.CloseReason) {
		closed.Store(true)
		a.releaseDialog("settings")
	})

	heading := func(text string) {
		l, err := walk.NewLabel(dlg)
		if err != nil {
			log.Printf("settings heading: %v", err)
			return
		}
		_ = l.SetText(text)
		if f, err := walk.NewFont("Arial", 12, walk.FontBold); err == nil {
			l.SetFont(f)
		}
	}

	heading("Devices")
	if l, err := walk.NewLabel(dlg); err == nil {
		_ = l.SetText("Tick the devices whose battery the tray icon may show.")
		l.SetTextColor(grayText)
	}

	var showAll *walk.CheckBox
	var status *walk.Label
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
			status = l
			_ = l.SetText("Scanning Bluetooth devices...")
			l.SetTextColor(grayText)
		}
	}

	// checked mirrors the user's selection. Keeping entries for devices that are
	// filtered out of the table stops them from being dropped on save.
	checked := make(map[string]bool)
	for _, name := range a.settings.VisibleDevices() {
		checked[name] = true
	}
	model := &deviceTableModel{checked: checked}

	if tv, err := walk.NewTableView(dlg); err != nil {
		log.Printf("settings table: %v", err)
	} else {
		tv.SetCheckBoxes(true)
		tv.SetAlternatingRowBG(true)
		tv.SetLastColumnStretched(true)

		columns := []struct {
			title string
			width int
		}{
			{"Device", 340},
			{"Battery", 90},
			{"Status", 120},
		}
		for _, column := range columns {
			tvc := walk.NewTableViewColumn()
			_ = tvc.SetTitle(column.title)
			_ = tvc.SetWidth(column.width)
			if err := tv.Columns().Add(tvc); err != nil {
				log.Printf("settings column: %v", err)
			}
		}

		if err := tv.SetModel(model); err != nil {
			log.Printf("settings table model: %v", err)
		}
		_ = vbox.SetStretchFactor(tv, 1)
	}

	heading("Notifications")

	var notifyBox *walk.CheckBox
	if cb, err := walk.NewCheckBox(dlg); err == nil {
		notifyBox = cb
		cb.SetText("Show low battery notifications")
		cb.SetChecked(a.settings.NotificationsEnabled())
	}

	var saveBtn, cancelBtn *walk.PushButton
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
		if b, err := walk.NewPushButton(buttons); err == nil {
			cancelBtn = b
			b.SetText("Cancel")
			b.Clicked().Attach(func() { dlg.Close(0) })
		}
	}

	// Enter saves, Esc cancels, like the other windows of the system.
	if saveBtn != nil {
		if err := dlg.SetDefaultButton(saveBtn); err != nil {
			log.Printf("settings default button: %v", err)
		}
	}
	if cancelBtn != nil {
		if err := dlg.SetCancelButton(cancelBtn); err != nil {
			log.Printf("settings cancel button: %v", err)
		}
	}

	var all []bt.Device

	rebuild := func() {
		shown := all
		if showAll == nil || !showAll.Checked() {
			shown = make([]bt.Device, 0, len(all))
			for _, d := range all {
				if d.Connected {
					shown = append(shown, d)
				}
			}
		}

		model.devices = shown
		model.PublishRowsReset()

		if status == nil {
			return
		}
		switch {
		case len(all) == 0:
			_ = status.SetText("No devices found")
		case len(shown) == 0:
			_ = status.SetText("No connected devices - tick the box to see all")
		default:
			_ = status.SetText(fmt.Sprintf("%d of %d shown", len(shown), len(all)))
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
			rebuild()
		})
	}()
}
