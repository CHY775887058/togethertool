package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type Config struct {
	DeviceName  string `json:"device_name"`
	ListenPort  uint16 `json:"listen_port"`
	DownloadDir string `json:"download_dir"`
	DataDir     string `json:"data_dir"`
}

func DefaultConfig() *Config {
	// 使用可执行文件所在目录下的 data 子目录，避免中文路径问题
	exePath, err := os.Executable()
	var dataDir string
	if err == nil {
		dataDir = filepath.Join(filepath.Dir(exePath), "data")
	} else {
		appData := os.Getenv("APPDATA")
		dataDir = filepath.Join(appData, "TogetherTool")
	}
	hostname, _ := os.Hostname()
	downloadDir := filepath.Join(os.Getenv("USERPROFILE"), "Downloads")

	return &Config{
		DeviceName:  hostname,
		ListenPort:  9527,
		DownloadDir: downloadDir,
		DataDir:     dataDir,
	}
}

func (c *Config) configPath() string {
	return filepath.Join(c.DataDir, "config.json")
}

func (c *Config) Load() error {
	path := c.configPath()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			defaults := DefaultConfig()
			*c = *defaults
			return nil
		}
		return err
	}
	if err := json.Unmarshal(data, c); err != nil {
		return err
	}
	return nil
}

func (c *Config) Save() error {
	if err := os.MkdirAll(c.DataDir, 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(c.configPath(), data, 0644)
}
