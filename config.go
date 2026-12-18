package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"maunium.net/go/mautrix/id"
)

type Config struct {
	ServerURL string    `yaml:"server_url"`
	RoomID    id.RoomID `yaml:"room_id"`
	User      string    `yaml:"user"`
	Pass      string    `yaml:"pass"`

	// Optional settings.
	DataDir    string   `yaml:"data_dir"`    // where the login session is persisted (default ./data)
	Prefixes   []string `yaml:"prefixes"`    // text command sigils (default ["!", "/"])
	DeviceName string   `yaml:"device_name"` // initial device display name
	LogLevel   string   `yaml:"log_level"`   // zerolog level (default info)
}

func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err = yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", path, err)
	}
	switch {
	case cfg.ServerURL == "":
		return nil, errors.New("server_url is required")
	case cfg.RoomID == "":
		return nil, errors.New("room_id is required")
	case cfg.User == "":
		return nil, errors.New("user is required")
	case cfg.Pass == "":
		return nil, errors.New("pass is required")
	}
	if cfg.DataDir == "" {
		cfg.DataDir = "./data"
	}
	if len(cfg.Prefixes) == 0 {
		cfg.Prefixes = []string{"!", "/"}
	}
	if cfg.DeviceName == "" {
		cfg.DeviceName = "MSC4604 buttons bot"
	}
	if cfg.LogLevel == "" {
		cfg.LogLevel = "info"
	}
	return &cfg, nil
}

// Session is the persisted login, so restarts don't create a new device every time.
type Session struct {
	ServerURL   string      `json:"server_url"`
	UserID      id.UserID   `json:"user_id"`
	DeviceID    id.DeviceID `json:"device_id"`
	AccessToken string      `json:"access_token"`
}

func (cfg *Config) sessionPath() string {
	return filepath.Join(cfg.DataDir, "session.json")
}

func (cfg *Config) LoadSession() *Session {
	data, err := os.ReadFile(cfg.sessionPath())
	if err != nil {
		return nil
	}
	var s Session
	if json.Unmarshal(data, &s) != nil || s.AccessToken == "" || s.ServerURL != cfg.ServerURL {
		return nil
	}
	return &s
}

func (cfg *Config) SaveSession(s *Session) error {
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(s, "", "  ")
	return os.WriteFile(cfg.sessionPath(), data, 0o600)
}

func (cfg *Config) ClearSession() {
	_ = os.Remove(cfg.sessionPath())
}
