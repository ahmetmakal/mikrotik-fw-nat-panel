package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	HTTPAddr    string
	DataDir     string
	PanelUser   string
	PanelPass   string
	PanelSecret string
}

func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:    getenv("HTTP_ADDR", ":8080"),
		DataDir:     getenv("DATA_DIR", "./data"),
		PanelUser:   getenv("PANEL_USER", "admin"),
		PanelPass:   os.Getenv("PANEL_PASS"),
		PanelSecret: os.Getenv("PANEL_SECRET"),
	}
	if cfg.PanelPass == "" {
		return cfg, fmt.Errorf("PANEL_PASS is required")
	}
	if cfg.PanelSecret == "" {
		return cfg, fmt.Errorf("PANEL_SECRET is required (min 32 chars recommended)")
	}
	if len(cfg.PanelSecret) < 16 {
		return cfg, fmt.Errorf("PANEL_SECRET must be at least 16 characters")
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func GetenvBool(key string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}
