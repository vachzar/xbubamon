// Package settings persists the user's preferences in the same location and
// format the Python version used, so an existing install keeps working.
package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// DefaultThresholds is used when the settings file has no threshold list.
var DefaultThresholds = []int{30, 20, 10}

type data struct {
	VisibleDevices         []string `json:"visible_devices"`
	NotificationsEnabled   bool     `json:"notifications_enabled"`
	NotificationThresholds []int    `json:"notification_thresholds"`
}

// Store is a settings file loaded into memory. It is safe for concurrent use.
type Store struct {
	path string

	mu   sync.Mutex
	data data
}

// Path returns %APPDATA%\BT Battery\settings.json.
func Path() (string, error) {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		appData = home
	}
	return filepath.Join(appData, "BT Battery", "settings.json"), nil
}

// Load reads the settings file, falling back to defaults when it is missing or
// corrupt.
func Load(path string) *Store {
	s := &Store{path: path, data: defaultData()}

	buf, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	var d data
	if err := json.Unmarshal(buf, &d); err != nil {
		return s
	}
	if d.NotificationThresholds == nil {
		d.NotificationThresholds = DefaultThresholds
	}
	if d.VisibleDevices == nil {
		d.VisibleDevices = []string{}
	}
	s.data = d
	return s
}

func defaultData() data {
	return data{
		VisibleDevices:         []string{},
		NotificationsEnabled:   true,
		NotificationThresholds: append([]int(nil), DefaultThresholds...),
	}
}

// VisibleDevices returns the devices the user pinned in the settings window.
func (s *Store) VisibleDevices() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.data.VisibleDevices...)
}

// SetVisibleDevices replaces the pinned device list and saves the file.
func (s *Store) SetVisibleDevices(devices []string) error {
	if devices == nil {
		devices = []string{}
	}
	s.mu.Lock()
	s.data.VisibleDevices = devices
	payload, err := s.marshalLocked()
	s.mu.Unlock()
	if err != nil {
		return err
	}
	return s.write(payload)
}

// NotificationsEnabled reports whether low-battery notifications are wanted.
func (s *Store) NotificationsEnabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.NotificationsEnabled
}

// SetNotificationsEnabled turns low-battery notifications on or off and saves
// the file.
func (s *Store) SetNotificationsEnabled(enabled bool) error {
	s.mu.Lock()
	s.data.NotificationsEnabled = enabled
	payload, err := s.marshalLocked()
	s.mu.Unlock()
	if err != nil {
		return err
	}
	return s.write(payload)
}

// Thresholds returns the ascending-importance battery thresholds.
func (s *Store) Thresholds() []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]int(nil), s.data.NotificationThresholds...)
}

func (s *Store) marshalLocked() ([]byte, error) {
	return json.MarshalIndent(s.data, "", "  ")
}

// write replaces the file atomically so a crash cannot truncate it.
func (s *Store) write(payload []byte) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}

	tmp := s.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(payload); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
