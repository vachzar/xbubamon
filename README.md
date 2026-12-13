# 🔋 XBubamon

![XBubamon Logo](logo.png)

> Bluetooth Speaker Battery Monitor for Windows System Tray

---

## Features

- Real-time battery monitoring for Bluetooth speakers/headphones
- Horizontal battery tray icon: fill length and colour show the level at a glance
- Multi-device display with user selection
- Battery notifications at configurable thresholds
- Auto-refresh every 60 seconds
- Lightweight: a single ~5 MB native executable, no runtime to install

## Supported Devices

- Bluetooth Speaker
- Bluetooth Headphone / Headset
- Bluetooth Earbuds / Buds
- Any device with A2DP / AVRCP / Handsfree profile

## Requirements

- Windows 10/11
- Bluetooth adapter
- Paired Bluetooth speaker/headphone
- Go 1.22+ (only to build from source)

## Quick Start

### Build from Source

```bat
build.bat
```

The script regenerates `rsrc.syso` (icon + manifest), then writes `dist\XBubamon.exe`.

### Manual Build

```bat
go build -trimpath -ldflags "-H windowsgui -s -w" -o dist\XBubamon.exe .
```

Run it with `dist\XBubamon.exe`. For a console-backed run while debugging, drop
`-H windowsgui` and use `go run .`.

`rsrc.syso` is committed so the build works offline. To regenerate it after
editing `app.manifest` or `icon.ico`:

```bat
go run github.com/akavel/rsrc@latest -manifest app.manifest -ico icon.ico -o rsrc.syso -arch amd64
```

The embedded manifest is not optional: it requests comctl32 v6, without which the
tray icon cannot be created.

### Tests

```bat
go test ./...
```

## How It Works

### Direct Windows API Access

There is no PowerShell, WMI or registry scraping involved. The app calls
`SetupAPI` (`SetupDiGetClassDevs`, `SetupDiGetDeviceProperty`) and `CfgMgr32`
directly through `syscall`, so a full scan takes a few milliseconds instead of
several seconds.

### Connection Detection

Uses the Windows device property `{83DA6326-97A6-4088-9453-A1923F573B29} 15`.
The flag is only present on the top level `BTHENUM\DEV_<MAC>` node, so all
sibling nodes that share a base name (`Play 2`, `Play 2 Avrcp Transport`,
`Play 2 Hands-Free AG`) are treated as one device.

### Battery Reading

Uses the Windows device property `{104EA319-6EE2-4701-BD47-8DDBF425BBE5} 2`,
published on the `<name> Hands-Free AG` node and read as `DEVPROP_TYPE_BYTE`
(0-100%).

### Detection Flow

```
1. Enumerate present BTHENUM device nodes
2. Keep the ones without a device problem code (equivalent to -Status OK)
3. Group them by base name
4. Read the battery level and the connected flag per group
5. Prefer a connected device, then display it in the system tray
```

## System Tray Icon

The icon is drawn lying on its side, with the cap on the right and the level
filling from the left. Windows gives every notification area icon a fixed square
cell (16 px at 100 % scaling, 20 px at 125 %), so the shape cannot be wider than
tall - drawing it horizontally and edge to edge is what makes it read as a wide
battery. When no connected device reports a level, a bold red cross replaces the
battery: a cross drawn inside the small battery body would be unreadable.

### Connected States

| Icon | Description |
|------|-------------|
| Green battery (>60%) | Battery full |
| Yellow battery (31-60%) | Battery medium |
| Red battery (30% and below) | Battery low |

### Disconnected State

| Icon | Description |
|------|-------------|
| Red cross | No connected device reporting a level |

## Menu Options

- **Refresh** - Rescan devices
- **Devices** - Show the detected devices, their battery levels and when they were last scanned
- **Settings** - Select which devices to display
- **About** - Application name, version and copyright
- **Quit** - Exit application

## Settings

### Device Selection

Open Settings to see the detected Bluetooth devices, with a green dot for the
connected ones. Check/uncheck devices to show in tray; the first checked device
that reports a battery level wins. "Show disconnected devices" reveals the rest.

### Notifications

Battery notifications appear when the level drops to a threshold
(`30`, `20`, `10` by default). Each threshold fires once and is re-armed when the
battery charges back above it. Uncheck **Show low battery notifications** in the
settings window to turn them off completely.

## Configuration

Settings and the log live in `%APPDATA%\BT Battery\`:

```json
{
  "visible_devices": ["Play 2 Avrcp Transport"],
  "notifications_enabled": true,
  "notification_thresholds": [30, 20, 10]
}
```

`xbubamon.log` in the same folder holds the scan log, which is the first place to
look when something misbehaves.

## Troubleshooting

### "No device" / Icon not showing

1. Make sure speaker/headphone is **paired** and **connected**
2. Check **Settings > Bluetooth & devices** - device must be active
3. Check `%APPDATA%\BT Battery\xbubamon.log`

### Battery not showing (shows "?")

1. Device may not support battery reporting
2. Try disconnecting & reconnecting device
3. Restart Bluetooth service:
   ```powershell
   Restart-Service bthserv
   ```

### Notifications not appearing

1. Check Windows notification settings
2. Make sure notifications are enabled in the app settings

## Tech Stack

- **Go 1.22+** (CGO disabled, single static binary)
- **lxn/walk** - Win32 GUI and tray icon
- **golang.org/x/sys** - Win32 API bindings
- **SetupAPI / CfgMgr32** - Bluetooth device enumeration and properties

## Project Structure

```
bluetooth_battery_monitor/
├── main.go                        # Entry point, logging, tray bootstrap
├── internal/
│   ├── bt/                        # SetupAPI enumeration and battery scan
│   ├── icon/                      # GDI tray icon renderer
│   ├── notify/                    # Threshold notification state machine
│   ├── settings/                  # %APPDATA% JSON store
│   └── ui/                        # Tray icon, menu, Devices/Settings/About, toast
├── app.manifest                   # comctl32 v6 + DPI awareness
├── rsrc.syso                      # Generated resources (manifest + icon)
├── build.bat                      # Build script -> dist\XBubamon.exe
├── icon.ico / icon.png / logo.png # App artwork
├── go.mod / go.sum
├── README.md
└── .gitignore
```

## Version History

### v0.1.0 (2026)

- Initial release
- Real-time battery monitoring
- Smart connection detection
- System tray integration
- Multi-device support
- Battery notifications
- Custom dragon icon
- Rewritten in Go: native Win32 API access, ~4 MB executable, instant scans

## Author

**JARxAI**

- Copyright (C) 2026

## License

MIT License

---

Made with Go and Bluetooth magic.

## Tips

### Run on Startup

1. Build to EXE first
2. Copy EXE to startup folder:
   ```
   %APPDATA%\Microsoft\Windows\Start Menu\Programs\Startup
   ```

### Create Shortcut

1. Right-click EXE → Create shortcut
2. Copy shortcut to Desktop or Start Menu

### Auto-start with Windows

```powershell
# Add to registry (run as admin)
reg add "HKCU\Software\Microsoft\Windows\CurrentVersion\Run" /v "XBubamon" /d "C:\Path\To\XBubamon.exe" /f
```

---
