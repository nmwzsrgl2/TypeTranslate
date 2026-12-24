package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// Config is the complete persistent configuration. No translated text,
// history or cache is ever stored here. PricePerMillion is the user's token
// price in CNY per 1,000,000 tokens, used only for local cost estimates.
type Config struct {
	APIURL          string  `json:"api_url"`
	APIKey          string  `json:"api_key"`
	Model           string  `json:"model"`
	Hotkey          string  `json:"hotkey"`
	AutoStart       bool    `json:"auto_start"`
	PricePerMillion float64 `json:"price_per_million"`
}

// DefaultConfig returns the first-run configuration.
func DefaultConfig() Config {
	return Config{
		APIURL: "https://api.deepseek.com/chat/completions",
		Model:  "deepseek-chat",
		Hotkey: "Alt+Q",
	}
}

// ConfigPath returns %APPDATA%\TypeTranslate\config.json on Windows (or the
// equivalent user config directory on other systems).
func ConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "TypeTranslate", "config.json"), nil
}

// LoadConfig reads path. When the file does not exist it returns the default
// config and exists=false without an error. Invalid JSON returns the default
// config, exists=true and an error so the caller can inform the user.
func LoadConfig(path string) (cfg Config, exists bool, err error) {
	cfg = DefaultConfig()
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		if errors.Is(readErr, os.ErrNotExist) {
			return cfg, false, nil
		}
		return cfg, true, fmt.Errorf("读取配置文件失败：%w", readErr)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return DefaultConfig(), true, fmt.Errorf("配置文件格式错误：%w", err)
	}
	if strings.TrimSpace(cfg.Hotkey) == "" {
		cfg.Hotkey = DefaultConfig().Hotkey
	}
	if _, perr := ParseHotkey(cfg.Hotkey); perr != nil {
		cfg.Hotkey = DefaultConfig().Hotkey
	}
	if math.IsNaN(cfg.PricePerMillion) || math.IsInf(cfg.PricePerMillion, 0) || cfg.PricePerMillion < 0 {
		cfg.PricePerMillion = 0
	}
	return cfg, true, nil
}

// SaveConfig atomically writes cfg as UTF-8 JSON with user-only permissions.
func SaveConfig(path string, cfg Config) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("创建配置目录失败：%w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化配置失败：%w", err)
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("写入配置失败：%w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("保存配置失败：%w", err)
	}
	return nil
}
