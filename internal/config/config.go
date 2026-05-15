package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type Config struct {
	LastHost string `json:"lastHost"`
}

const configFileName = "matrix.json"

// DefaultPath returns the config file path next to the binary.
func DefaultPath() string {
	exe, err := os.Executable()
	if err != nil {
		return configFileName
	}
	return filepath.Join(filepath.Dir(exe), configFileName)
}

// Load reads the config from disk. Returns a zero Config if the file doesn't exist.
func Load(path string) Config {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}
	}
	var c Config
	json.Unmarshal(data, &c)
	return c
}

// Save writes the config to disk.
func Save(path string, c Config) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}
