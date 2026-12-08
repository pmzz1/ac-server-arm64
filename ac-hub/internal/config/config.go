package config

import (
	"os"
	"strconv"
	"strings"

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

type CruiseDownload struct {
	Label       string `yaml:"label" json:"label"`
	Description string `yaml:"description" json:"description"`
	Code        string `yaml:"code" json:"code"`
	DirectURL   string `yaml:"direct_url" json:"directUrl"`
	PortalURL   string `yaml:"portal_url" json:"portalUrl"`
}

type CruiseAutopilotConfig struct {
	Enabled          bool   `yaml:"enabled"`
	Schedule         string `yaml:"schedule"`
	SplinePath       string `yaml:"spline_path"`
	CarCount         int    `yaml:"car_count"`
	TargetCPUPercent int    `yaml:"target_cpu_percent"`
}

type CruiseCar struct {
	Model string `json:"model"`
	Name  string `json:"name"`
	Brand string `json:"brand"`
}

type CruiseEntryConfig struct {
	ID          string           `yaml:"id"`
	Enabled     bool             `yaml:"enabled"`
	NavBadge    string           `yaml:"nav_badge"`
	NavLabel    string           `yaml:"nav_label"`
	Accent      string           `yaml:"accent"`
	Badges      []string         `yaml:"badges"`
	Tags        []string         `yaml:"tags"`
	LengthLabel string           `yaml:"length_label"`
	Name        string           `yaml:"name"`
	TrackLabel  string           `yaml:"track_label"`
	TrackID     string           `yaml:"track_id"`
	JoinURL     string           `yaml:"join_url"`
	InfoURL     string           `yaml:"info_url"`
	MaxPlayers  int              `yaml:"max_players"`
	Cars        []string         `yaml:"cars"`
	Downloads   []CruiseDownload `yaml:"downloads"`
}

type CruiseConfig struct {
	Enabled     bool                  `yaml:"enabled"`
	Name        string                `yaml:"name"`
	TrackLabel  string                `yaml:"track_label"`
	TrackID     string                `yaml:"track_id"`
	JoinURL     string                `yaml:"join_url"`
	InfoURL     string                `yaml:"info_url"`
	MainInfoURL string                `yaml:"main_info_url"`
	MaxPlayers  int                   `yaml:"max_players"`
	Cars        []string              `yaml:"cars"`
	Downloads   []CruiseDownload      `yaml:"downloads"`
	Autopilot   CruiseAutopilotConfig `yaml:"autopilot"`
}

type CruiseStatus struct {
	ID               string           `json:"id,omitempty"`
	Enabled          bool             `json:"enabled"`
	Online           bool             `json:"online"`
	NavBadge         string           `json:"navBadge,omitempty"`
	NavLabel         string           `json:"navLabel,omitempty"`
	Accent           string           `json:"accent,omitempty"`
	Badges           []string         `json:"badges,omitempty"`
	Tags             []string         `json:"tags,omitempty"`
	LengthLabel      string           `json:"lengthLabel,omitempty"`
	Name             string           `json:"name"`
	TrackLabel       string           `json:"trackLabel,omitempty"`
	TrackID          string           `json:"trackId,omitempty"`
	JoinURL          string           `json:"joinUrl"`
	ConnectedDrivers int              `json:"connectedDrivers"`
	MaxClients       int              `json:"maxClients"`
	Cars             []CruiseCar      `json:"cars,omitempty"`
	Downloads        []CruiseDownload `json:"downloads,omitempty"`
}

type Config struct {
	Listen             string              `yaml:"listen"`
	DB                 string              `yaml:"db"`
	ACServerDir        string              `yaml:"ac_server_dir"`
	Plugin             PluginConfig        `yaml:"plugin"`
	Server             ServerConfig        `yaml:"server"`
	Public             PublicConfig        `yaml:"public"`
	Cruise             CruiseConfig        `yaml:"cruise"`
	Cruises            []CruiseEntryConfig `yaml:"cruises"`
	RealtimeIntervalMs int                 `yaml:"realtime_interval_ms"`
}

// EffectiveCruises returns all enabled parallel cruise/freeroam entries,
// falling back cleanly to the legacy single-instance Cruise config when Cruises is unset.
func (c *Config) EffectiveCruises() []CruiseEntryConfig {
	if c == nil {
		return nil
	}
	if len(c.Cruises) > 0 {
		out := make([]CruiseEntryConfig, 0, len(c.Cruises))
		for i, item := range c.Cruises {
			if !item.Enabled {
				continue
			}
			item.ID = strings.TrimSpace(item.ID)
			if item.ID == "" {
				if i == 0 {
					item.ID = "shutoko"
				} else {
					item.ID = "cruise-" + strconv.Itoa(i+1)
				}
			}
			out = append(out, item)
		}
		return out
	}
	if !c.Cruise.Enabled {
		return nil
	}
	return []CruiseEntryConfig{
		{
			ID:          "shutoko",
			Enabled:     true,
			NavBadge:    "C1",
			NavLabel:    "SHUTOKO",
			Accent:      "#007a4d",
			Badges:      []string{"C1", "B"},
			Tags:        []string{"24/7", "AI Traffic"},
			LengthLabel: "190 km",
			Name:        c.Cruise.Name,
			TrackLabel:  c.Cruise.TrackLabel,
			TrackID:     c.Cruise.TrackID,
			JoinURL:     c.Cruise.JoinURL,
			InfoURL:     c.Cruise.InfoURL,
			MaxPlayers:  c.Cruise.MaxPlayers,
			Cars:        c.Cruise.Cars,
			Downloads:   c.Cruise.Downloads,
		},
	}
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
		Cruise: CruiseConfig{
			Enabled: false,
			Autopilot: CruiseAutopilotConfig{
				Enabled:          false,
				Schedule:         "tidal",
				CarCount:         24,
				TargetCPUPercent: 25,
			},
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
