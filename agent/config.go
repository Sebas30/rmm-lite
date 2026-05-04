package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type Config struct {
	ServerURL string `json:"serverUrl"`
}

// configPath devuelve la ruta del archivo de configuración.
// En Windows: C:\ProgramData\RMMAgent\config.json
func configPath() (string, error) {
	dir := os.Getenv("ProgramData")
	if dir == "" {
		dir = "C:\\ProgramData"
	}
	configDir := filepath.Join(dir, "RMMAgent")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return "", err
	}
	return filepath.Join(configDir, "config.json"), nil
}

func loadConfig() (*Config, error) {
	path, err := configPath()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			// Config por defecto si no existe
			cfg := &Config{ServerURL: "ws://localhost:8080/ws/agent"}
			saveConfig(cfg)
			return cfg, nil
		}
		return nil, err
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("config inválido: %w", err)
	}
	return &cfg, nil
}

func saveConfig(cfg *Config) error {
	path, err := configPath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}