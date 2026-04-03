package config

import (
	"encoding/json"
	"fmt"
	"os"
)

type Config struct {
	Server     ServerConfig     `json:"server"`
	Filesystem FilesystemConfig `json:"filesystem"`
	Thumbnails ThumbnailsConfig `json:"thumbnails"`
}

type ServerConfig struct {
	Address string `json:"address"`
}

type FilesystemConfig struct {
	RootPath string `json:"root_path"`
}

type ThumbnailsConfig struct {
	Enabled bool `json:"enabled"`
	MaxSize int  `json:"max_size"`
}

func Load(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("open config: %w", err)
	}
	defer f.Close()

	var cfg Config
	if err := json.NewDecoder(f).Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}

	cfg.applyDefaults()

	return cfg, nil
}

func (c *Config) applyDefaults() {
	if c.Server.Address == "" {
		c.Server.Address = ":8090"
	}
	if c.Filesystem.RootPath == "" {
		c.Filesystem.RootPath = "./content"
	}
	if c.Thumbnails.MaxSize <= 0 {
		c.Thumbnails.MaxSize = 300
	}
}