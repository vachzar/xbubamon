// Package notify tracks which low-battery thresholds already produced a
// notification for each device.
package notify

import (
	"strconv"
	"strings"
	"sync"
)

// Settings is the subset of the settings store the manager needs.
type Settings interface {
	NotificationsEnabled() bool
	Thresholds() []int
}

// Manager remembers which thresholds were already reported.
type Manager struct {
	settings Settings

	mu       sync.Mutex
	notified map[string]bool
}

// New returns a Manager bound to the given settings.
func New(settings Settings) *Manager {
	return &Manager{settings: settings, notified: make(map[string]bool)}
}

// Check reports whether the given battery level crosses a threshold for the
// first time since the last recovery. A device is reported at most once per
// threshold until its battery climbs back above the highest threshold.
func (m *Manager) Check(deviceName string, battery int) bool {
	if !m.settings.NotificationsEnabled() {
		return false
	}

	thresholds := m.settings.Thresholds()
	if len(thresholds) == 0 {
		return false
	}

	if battery > highest(thresholds) {
		m.reset(deviceName)
		return false
	}

	for _, threshold := range thresholds {
		if battery > threshold {
			continue
		}
		// The first matching threshold is the one that counts, exactly like the
		// original implementation, so a level below 20% does not fire twice.
		key := deviceName + "_" + strconv.Itoa(threshold)
		m.mu.Lock()
		alreadyNotified := m.notified[key]
		m.notified[key] = true
		m.mu.Unlock()
		return !alreadyNotified
	}

	return false
}

// Cleanup keeps the bookkeeping map bounded.
func (m *Manager) Cleanup(maxEntries int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.notified) <= maxEntries {
		return
	}
	excess := len(m.notified) - 50
	for k := range m.notified {
		if excess <= 0 {
			break
		}
		delete(m.notified, k)
		excess--
	}
}

func (m *Manager) reset(deviceName string) {
	prefix := deviceName + "_"
	m.mu.Lock()
	defer m.mu.Unlock()
	for k := range m.notified {
		if strings.HasPrefix(k, prefix) {
			delete(m.notified, k)
		}
	}
}

func highest(values []int) int {
	max := values[0]
	for _, v := range values[1:] {
		if v > max {
			max = v
		}
	}
	return max
}
