// Package ui builds the tray icon, its menu and the windows it opens.
package ui

import (
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/win"

	"github.com/vachzar/xbubamon/internal/bt"
	"github.com/vachzar/xbubamon/internal/icon"
	"github.com/vachzar/xbubamon/internal/notify"
	"github.com/vachzar/xbubamon/internal/settings"
)

const (
	// Version is the released application version.
	Version = "0.1.0"
	// AppName is the name shown in window titles.
	AppName = "XBubamon v" + Version
	// Copyright is shown in the about window.
	Copyright = "Copyright (C) 2026 by JARxAI"

	refreshInterval = 60 * time.Second

	// disconnectedKey is the icon cache slot used when no device is shown.
	disconnectedKey = -1
)

// App owns the tray icon and keeps the battery state up to date.
type App struct {
	mw       *walk.MainWindow
	ni       *walk.NotifyIcon
	settings *settings.Store
	notifier *notify.Manager
	logo     []byte

	// refreshing makes sure only one scan runs at a time; callers that arrive
	// during a scan return immediately instead of queueing up.
	refreshing atomic.Bool

	stateMu  sync.Mutex
	devices  []bt.Device
	display  *bt.Device
	lastScan time.Time

	// icons is keyed by level and rendered size. Reusing *walk.Icon values keeps
	// walk's global icon cache bounded, since it never evicts entries.
	iconsMu   sync.Mutex
	icons     map[iconKey]*walk.Icon
	dialogsMu sync.Mutex
	dialogs   map[string]bool
}

// iconKey identifies a cached tray icon: the level it shows plus the pixel size
// it was rendered at, so a change of display scaling produces a new icon.
type iconKey struct {
	level int
	edge  int
}

// New creates the tray icon, performs the first scan and starts the poller.
func New(mw *walk.MainWindow, store *settings.Store, logo []byte) (*App, error) {
	ni, err := walk.NewNotifyIcon(mw)
	if err != nil {
		return nil, err
	}

	a := &App{
		mw:       mw,
		ni:       ni,
		settings: store,
		notifier: notify.New(store),
		logo:     logo,
		icons:    make(map[iconKey]*walk.Icon),
		dialogs:  make(map[string]bool),
	}

	if err := a.buildMenu(); err != nil {
		ni.Dispose()
		return nil, err
	}

	a.refreshSync()

	if err := ni.SetVisible(true); err != nil {
		ni.Dispose()
		return nil, err
	}

	go a.poll()

	return a, nil
}

func (a *App) poll() {
	ticker := time.NewTicker(refreshInterval)
	defer ticker.Stop()
	for range ticker.C {
		a.Refresh()
	}
}

// Refresh rescans in the background. Concurrent calls are dropped.
func (a *App) Refresh() {
	if !a.refreshing.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer a.refreshing.Store(false)
		a.refreshSync()
	}()
}

func (a *App) refreshSync() {
	devices, err := bt.ScanAudio()
	if err != nil {
		log.Printf("scan audio devices: %v", err)
		return
	}
	log.Printf("found %d audio devices", len(devices))

	display := a.pickDisplay(devices)

	a.stateMu.Lock()
	a.devices = devices
	a.display = display
	a.lastScan = time.Now()
	a.stateMu.Unlock()

	for i := range devices {
		battery := devices[i].Battery
		if battery == nil {
			continue
		}
		if a.notifier.Check(devices[i].Name, *battery) {
			a.notifyLowBattery(devices[i].Name, *battery)
		}
	}
	a.notifier.Cleanup(100)

	a.applyTray()
}

// pickDisplay chooses the device whose level the tray icon shows. It mirrors the
// preference order of the original app and persists the first device it finds
// when the user has not pinned anything yet.
func (a *App) pickDisplay(devices []bt.Device) *bt.Device {
	visible := a.settings.VisibleDevices()

	if len(visible) > 0 {
		if d := bestDevice(devices, func(d bt.Device) bool { return contains(visible, d.Name) }); d != nil {
			return d
		}
		return bestDevice(devices, func(bt.Device) bool { return true })
	}

	display := bestDevice(devices, func(bt.Device) bool { return true })
	if display == nil {
		return nil
	}
	if err := a.settings.SetVisibleDevices([]string{display.Name}); err != nil {
		log.Printf("save visible devices: %v", err)
	}
	return display
}

// bestDevice returns the first device of the allowed set that reports a level,
// preferring a connected one. A disconnected device is still returned as a
// fallback so the tooltip can name it, but the tray icon only shows a level for
// a connected one: a percentage that outlived the connection must not hide the
// disconnected state.
func bestDevice(devices []bt.Device, allowed func(bt.Device) bool) *bt.Device {
	var fallback *bt.Device
	for i := range devices {
		if devices[i].Battery == nil || !allowed(devices[i]) {
			continue
		}
		if devices[i].Connected {
			return &devices[i]
		}
		if fallback == nil {
			fallback = &devices[i]
		}
	}
	return fallback
}

// trayState decides the level the tray icon shows and its tooltip. Only a
// connected device yields a level: a reading that outlived the connection must
// not hide the disconnected icon.
func trayState(display *bt.Device) (*int, string) {
	if display == nil {
		return nil, "No device connected"
	}
	switch {
	case display.Connected && display.Battery != nil:
		return display.Battery, fmt.Sprintf("%s | %d%%", display.Name, *display.Battery)
	case display.Connected:
		return nil, display.Name + " | ?%"
	default:
		return nil, display.Name + " | disconnected"
	}
}

func (a *App) applyTray() {
	a.stateMu.Lock()
	battery, tooltip := trayState(a.display)
	a.stateMu.Unlock()

	ic := a.iconFor(battery)

	a.mw.Synchronize(func() {
		if ic != nil {
			if err := a.ni.SetIcon(ic); err != nil {
				log.Printf("set tray icon: %v", err)
			}
		}
		if err := a.ni.SetToolTip(tooltip); err != nil {
			log.Printf("set tray tooltip: %v", err)
		}
	})
}

func (a *App) iconFor(battery *int) *walk.Icon {
	level := disconnectedKey
	if battery != nil {
		level = *battery
	}

	// Rendering at the cell size the notification area uses keeps the icon
	// crisp: handing it a larger bitmap would make Windows resample it.
	dpi := a.ni.DPI()
	if dpi <= 0 {
		dpi = 96
	}
	edge := int(win.GetSystemMetricsForDpi(win.SM_CXSMICON, uint32(dpi)))
	if edge <= 0 {
		edge = 16
	}
	key := iconKey{level: level, edge: edge}

	a.iconsMu.Lock()
	defer a.iconsMu.Unlock()

	if ic, ok := a.icons[key]; ok {
		return ic
	}
	ic, err := walk.NewIconFromImageForDPI(icon.Render(battery, edge), dpi)
	if err != nil {
		log.Printf("render tray icon: %v", err)
		return nil
	}
	a.icons[key] = ic
	return ic
}

func (a *App) buildMenu() error {
	menu := a.ni.ContextMenu()

	item := func(text string, handler func()) error {
		action := walk.NewAction()
		if err := action.SetText(text); err != nil {
			return err
		}
		if handler != nil {
			action.Triggered().Attach(handler)
		}
		return menu.Actions().Add(action)
	}

	if err := item("&Refresh", a.Refresh); err != nil {
		return err
	}
	if err := item("&Devices", a.showDevices); err != nil {
		return err
	}
	if err := menu.Actions().Add(walk.NewSeparatorAction()); err != nil {
		return err
	}
	if err := item("&Settings...", a.showSettings); err != nil {
		return err
	}
	if err := item("&About", a.showAbout); err != nil {
		return err
	}
	if err := menu.Actions().Add(walk.NewSeparatorAction()); err != nil {
		return err
	}
	return item("&Quit", a.quit)
}

func (a *App) quit() {
	if err := a.ni.SetVisible(false); err != nil {
		log.Printf("hide tray icon: %v", err)
	}
	if err := a.ni.Dispose(); err != nil {
		log.Printf("dispose tray icon: %v", err)
	}
	walk.App().Exit(0)
}

// acquireDialog serialises the popup windows so a second click does not open a
// duplicate.
func (a *App) acquireDialog(name string) bool {
	a.dialogsMu.Lock()
	defer a.dialogsMu.Unlock()
	if a.dialogs[name] {
		return false
	}
	a.dialogs[name] = true
	return true
}

func (a *App) releaseDialog(name string) {
	a.dialogsMu.Lock()
	defer a.dialogsMu.Unlock()
	delete(a.dialogs, name)
}

// foreground brings a freshly shown window to the front, which it otherwise
// would not be because its owner is the hidden tray host window.
func foreground(w walk.Window) {
	win := w.Handle()
	setForeground(win)
}

func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
