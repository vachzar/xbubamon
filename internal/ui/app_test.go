//go:build windows

package ui

import (
	"testing"

	"github.com/vachzar/xbubamon/internal/bt"
)

func batteryLevel(v int) *int { return &v }

func TestTrayState(t *testing.T) {
	tests := []struct {
		name        string
		display     *bt.Device
		wantLevel   *int
		wantTooltip string
	}{
		{
			name:        "no device",
			display:     nil,
			wantLevel:   nil,
			wantTooltip: "No device connected",
		},
		{
			name:        "connected device with a level",
			display:     &bt.Device{Name: "Play 2", Battery: batteryLevel(65), Connected: true},
			wantLevel:   batteryLevel(65),
			wantTooltip: "Play 2 | 65%",
		},
		{
			name:        "connected device without a level",
			display:     &bt.Device{Name: "Play 2", Connected: true},
			wantLevel:   nil,
			wantTooltip: "Play 2 | ?%",
		},
		{
			name:        "disconnected device keeps no level",
			display:     &bt.Device{Name: "Play 2", Battery: batteryLevel(100), Connected: false},
			wantLevel:   nil,
			wantTooltip: "Play 2 | disconnected",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			level, tooltip := trayState(tt.display)

			switch {
			case level == nil && tt.wantLevel == nil:
			case level == nil || tt.wantLevel == nil:
				t.Fatalf("level = %v, want %v", level, tt.wantLevel)
			case *level != *tt.wantLevel:
				t.Fatalf("level = %d, want %d", *level, *tt.wantLevel)
			}

			if tooltip != tt.wantTooltip {
				t.Fatalf("tooltip = %q, want %q", tooltip, tt.wantTooltip)
			}
		})
	}
}
