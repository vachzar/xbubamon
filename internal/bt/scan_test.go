//go:build windows

package bt

import (
	"strconv"
	"testing"
)

func TestNormalize(t *testing.T) {
	tests := map[string]string{
		"Play 2 Avrcp Transport":     "Play 2",
		"Play 2 Hands-Free AG":       "Play 2",
		"KiiP DTS2i Hands-Free AG":   "KiiP DTS2i",
		"WH-1000XM4 Headphones":      "WH-1000XM4",
		"Soundcore Life Q30 Headset": "Soundcore Life Q30",
		"Budz (2)":                   "Budz2",
		"Plain Device":               "Plain Device",
	}
	for in, want := range tests {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolve(t *testing.T) {
	level := 90
	tests := []struct {
		name      string
		raw       []rawNode
		connected bool
		battery   *int
	}{
		{
			name: "connected parent with battery child",
			raw: []rawNode{
				{name: "Play 2", connected: true},
				{name: "Play 2 Hands-Free AG", battery: &level},
			},
			connected: true,
			battery:   &level,
		},
		{
			name: "disconnected battery is ignored",
			raw: []rawNode{
				{name: "KiiP DTS2i", battery: &level},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			connected, battery := resolve(tt.raw, Normalize(tt.raw[0].name))
			if connected != tt.connected {
				t.Errorf("connected = %t, want %t", connected, tt.connected)
			}
			if tt.battery == nil {
				if battery != nil {
					t.Errorf("battery = %d, want nil", *battery)
				}
			} else if battery == nil || *battery != *tt.battery {
				t.Errorf("battery = %v, want %d", battery, *tt.battery)
			}
		})
	}
}

func TestDecodeBoolean(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want int
	}{
		{name: "false", data: []byte{0}, want: 0},
		{name: "true", data: []byte{1}, want: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := decodeNumber(devPropTypeBoolean, tt.data)
			if !ok || got != tt.want {
				t.Errorf("decodeNumber(Boolean, %v) = (%d, %t), want (%d, true)", tt.data, got, ok, tt.want)
			}
		})
	}
}

func TestScanAudio(t *testing.T) {
	devices, err := ScanAudio()
	if err != nil {
		t.Fatalf("ScanAudio: %v", err)
	}
	if len(devices) == 0 {
		t.Skip("no Bluetooth audio devices present")
	}
	for _, d := range devices {
		level := "n/a"
		if d.Battery != nil {
			level = strconv.Itoa(*d.Battery) + "%"
		}
		t.Logf("%s: %s (connected=%t)", d.Name, level, d.Connected)
	}
}
