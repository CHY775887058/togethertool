package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.DeviceName == "" {
		t.Error("DeviceName is empty")
	}
	if cfg.ListenPort == 0 {
		t.Error("ListenPort is zero")
	}
	if cfg.DownloadDir == "" {
		t.Error("DownloadDir is empty")
	}
	if cfg.DataDir == "" {
		t.Error("DataDir is empty")
	}
}

func TestConfigSaveLoad(t *testing.T) {
	tmpDir := t.TempDir()

	cfg := &Config{
		DeviceName:  "TestDevice",
		ListenPort:  12345,
		DownloadDir: filepath.Join(tmpDir, "downloads"),
		DataDir:     tmpDir,
	}

	if err := cfg.Save(); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	// Verify file exists
	configPath := filepath.Join(tmpDir, "config.json")
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		t.Fatalf("config file not created at %s", configPath)
	}

	// Load into a new config
	loaded := &Config{
		DataDir: tmpDir,
	}
	if err := loaded.Load(); err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if loaded.DeviceName != cfg.DeviceName {
		t.Errorf("DeviceName mismatch: got %q, want %q", loaded.DeviceName, cfg.DeviceName)
	}
	if loaded.ListenPort != cfg.ListenPort {
		t.Errorf("ListenPort mismatch: got %d, want %d", loaded.ListenPort, cfg.ListenPort)
	}
	if loaded.DownloadDir != cfg.DownloadDir {
		t.Errorf("DownloadDir mismatch: got %q, want %q", loaded.DownloadDir, cfg.DownloadDir)
	}
}
