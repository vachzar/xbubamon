// Package bt enumerates Bluetooth devices and reads their battery level from
// the Windows device property store.
package bt

import (
	"regexp"
	"strings"
)

// Device is one entry of a scan result.
type Device struct {
	Name string
	// Battery is nil when no node of the device reports a level. A level can
	// outlive the connection, so Connected is the flag to look at for freshness.
	Battery *int
	// Connected reports the state of the matching device group.
	Connected bool
}

// audioName matches the friendly names the tray icon is interested in.
var audioName = regexp.MustCompile(`(?i)Audio|Speaker|Headphone|Headset|Buds|Sound|A2DP|AVRCP|Handsfree`)

// ignoredName filters out the generic Bluetooth infrastructure devices.
var ignoredName = regexp.MustCompile(`(?i)Microsoft Bluetooth|RFCOMM|Protocol`)

// nameSuffixes are stripped, case-insensitively, to obtain the base name that
// ties the sibling nodes of one physical device together. Longer suffixes must
// come first so the remaining text is fully removed.
var nameSuffixes = []string{
	" Avrcp Transport",
	" Hands-Free AG",
	" Hands-Free",
	" Handsfree",
	" Headset",
	" Headphones",
	" (",
	")",
}

// Normalize reduces a PnP friendly name to the base name shared by all of the
// device's child nodes, e.g. "Play 2 Avrcp Transport" -> "Play 2".
func Normalize(name string) string {
	for _, suffix := range nameSuffixes {
		name = replaceFold(name, suffix, "")
	}
	return name
}

func replaceFold(s, old, new string) string {
	if old == "" {
		return s
	}
	var b strings.Builder
	lowerOld := strings.ToLower(old)
	lowerS := strings.ToLower(s)
	for {
		idx := strings.Index(lowerS, lowerOld)
		if idx < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:idx])
		b.WriteString(new)
		s = s[idx+len(old):]
		lowerS = lowerS[idx+len(old):]
	}
}

type rawNode struct {
	name      string
	battery   *int
	connected bool
}

func readNodes() ([]rawNode, error) {
	nodes, h, err := enumNodes()
	if err != nil {
		return nil, err
	}
	defer releaseNodeSet(h)

	raw := make([]rawNode, 0, len(nodes))
	for _, n := range nodes {
		if !n.isOK() {
			continue
		}
		name := n.friendlyName()
		if name == "" {
			continue
		}
		raw = append(raw, rawNode{
			name:      name,
			battery:   n.battery(),
			connected: n.connected(),
		})
	}
	return raw, nil
}

// resolve collects the state of every node that belongs to one physical device,
// identified by its base name. Windows only sets the "connected" flag on the top
// level device node, while the battery level is reported by a child node.
func resolve(raw []rawNode, base string) (connected bool, battery *int) {
	lowerBase := strings.ToLower(base)

	for i := range raw {
		if !strings.Contains(strings.ToLower(raw[i].name), lowerBase) {
			continue
		}
		if raw[i].connected {
			connected = true
		}
		if battery == nil && raw[i].battery != nil {
			battery = raw[i].battery
		}
	}

	if !connected {
		battery = nil
	}
	return connected, battery
}

func scan(audioOnly bool) ([]Device, error) {
	raw, err := readNodes()
	if err != nil {
		return nil, err
	}

	seen := make(map[string]bool, len(raw))
	devices := make([]Device, 0, len(raw))

	for _, node := range raw {
		if audioOnly {
			if !audioName.MatchString(node.name) {
				continue
			}
		} else if ignoredName.MatchString(node.name) {
			continue
		}
		if seen[node.name] {
			continue
		}
		seen[node.name] = true

		connected, battery := resolve(raw, Normalize(node.name))
		devices = append(devices, Device{
			Name:      node.name,
			Battery:   battery,
			Connected: connected,
		})
	}

	return devices, nil
}

// ScanAudio returns battery levels for audio-capable Bluetooth devices. It is
// the cheap call used for every refresh.
func ScanAudio() ([]Device, error) {
	return scan(true)
}

// ScanAll returns every Bluetooth device, including the disconnected ones. It
// feeds the device picker in the settings window.
func ScanAll() ([]Device, error) {
	return scan(false)
}
