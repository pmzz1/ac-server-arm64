package config

import (
	"os"

	"gopkg.in/yaml.v3"
)

type PluginConfig struct {
	Listen string `yaml:"listen"`
	Send   string `yaml:"send"`
}

type ServerConfig struct {
	Managed        bool   `yaml:"managed"`
	AutoStart      bool   `yaml:"autostart"`
	Binary         string `yaml:"binary"`
	RestartBackoff bool   `yaml:"restart_backoff"`
}

type PublicConfig struct {
	ServerName string `yaml:"server_name"`
	SiteTitle  string `yaml:"site_title"`
	JoinURL    string `yaml:"join_url"`
}

type Config struct {
	Listen             string       `yaml:"listen"`
	DB                 string       `yaml:"db"`
	ACServerDir        string       `yaml:"ac_server_dir"`
	Plugin             PluginConfig `yaml:"plugin"`
	Server             ServerConfig `yaml:"server"`
	Public             PublicConfig `yaml:"public"`
	RealtimeIntervalMs int          `yaml:"realtime_interval_ms"`
}

func Default() *Config {
	return &Config{
		Listen:      "0.0.0.0:8780",
		DB:          "/opt/ac-hub/data/achub.db",
		ACServerDir: "/opt/ac-server",
		Plugin: PluginConfig{
			Listen: "127.0.0.1:12000",
			Send:   "127.0.0.1:11000",
		},
		Server: ServerConfig{
			Managed:        false,
			AutoStart:      true,
			Binary:         "/opt/ac-server/AssettoServer",
			RestartBackoff: true,
		},
		Public: PublicConfig{
			ServerName: "AC Hub Server",
			SiteTitle:  "AC Hub",
			JoinURL:    "",
		},
		RealtimeIntervalMs: 100,
	}
}

func Load(path string) (*Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, err
	}
	if cfg.RealtimeIntervalMs <= 0 {
		cfg.RealtimeIntervalMs = 100
	}
	if cfg.Server.Binary == "" && cfg.ACServerDir != "" {
		cfg.Server.Binary = cfg.ACServerDir + "/AssettoServer"
	}
	return cfg, nil
}

// PluginSender sends control commands to AssettoServer via the Kunos UDP plugin interface.
type PluginSender interface {
	SendChat(carID uint8, msg string) error
	BroadcastChat(msg string) error
	KickUser(carID uint8) error
	NextSession() error
	RestartSession() error
	AdminCommand(cmd string) error
}

// TestNotifier sends a test message through a configured notifier channel.
type TestNotifier interface {
	SendTest(kind, url, token, target string) error
}
