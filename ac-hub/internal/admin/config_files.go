package admin

import (
	"bytes"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/ini.v1"
	"gopkg.in/yaml.v3"
)

func init() {
	ini.PrettyFormat = false
	ini.PrettyEqual = false
}

// ServerFullConfig represents the structured AssettoServer configuration across
// server_cfg.ini, entry_list.ini, and extra_cfg.yml.
type ServerFullConfig struct {
	Server       ServerMainConfig   `json:"server"`
	Sessions     SessionsConfig     `json:"sessions"`
	Weather      []WeatherConfig    `json:"weather"`
	DynamicTrack DynamicTrackConfig `json:"dynamicTrack"`
	EntryList    []EntryListItem    `json:"entryList"`
	ExtraCfg     ExtraCfg           `json:"extraCfg"`
}

type ServerMainConfig struct {
	Name                string   `json:"name"`
	Password            string   `json:"password"`
	AdminPassword       string   `json:"adminPassword"`
	MaxClients          int      `json:"maxClients"`
	UDPPort             int      `json:"udpPort"`
	TCPPort             int      `json:"tcpPort"`
	HTTPPort            int      `json:"httpPort"`
	Track               string   `json:"track"`
	ConfigTrack         string   `json:"configTrack"`
	Cars                []string `json:"cars"`
	SunAngle            int      `json:"sunAngle"`
	TimeOfDayMult       float64  `json:"timeOfDayMult"`
	LegalTyres          string   `json:"legalTyres"`
	FuelRate            int      `json:"fuelRate"`
	DamageMultiplier    int      `json:"damageMultiplier"`
	TyreWearRate        int      `json:"tyreWearRate"`
	AllowedTyresOut     int      `json:"allowedTyresOut"`
	ABSAllowed          int      `json:"absAllowed"`
	TCAllowed           int      `json:"tcAllowed"`
	StabilityAllowed    int      `json:"stabilityAllowed"`
	AutoclutchAllowed   int      `json:"autoclutchAllowed"`
	TyreBlanketsAllowed int      `json:"tyreBlanketsAllowed"`
	ForceVirtualMirror  int      `json:"forceVirtualMirror"`
	PickupModeEnabled   int      `json:"pickupModeEnabled"`
	LockedEntryList     int      `json:"lockedEntryList"`
	LoopMode            int      `json:"loopMode"`
	WelcomeMessage      string   `json:"welcomeMessage"`
	RaceOverTime        int      `json:"raceOverTime"`
	ResultScreenTime    int      `json:"resultScreenTime"`
	StartRule           int      `json:"startRule"`
}

type SessionsConfig struct {
	Practice SessionEntryConfig `json:"practice"`
	Qualify  SessionEntryConfig `json:"qualify"`
	Race     SessionEntryConfig `json:"race"`
}

type SessionEntryConfig struct {
	Enabled  bool   `json:"enabled"`
	Name     string `json:"name"`
	Time     int    `json:"time"`
	Laps     int    `json:"laps"`
	IsOpen   int    `json:"isOpen"`
	WaitTime int    `json:"waitTime"`
}

type WeatherConfig struct {
	Graphics               string `json:"graphics"`
	BaseTemperatureAmbient int    `json:"baseTemperatureAmbient"`
	BaseTemperatureRoad    int    `json:"baseTemperatureRoad"`
	VariationAmbient       int    `json:"variationAmbient"`
	VariationRoad          int    `json:"variationRoad"`
	WindBaseSpeedMin       int    `json:"windBaseSpeedMin"`
	WindBaseSpeedMax       int    `json:"windBaseSpeedMax"`
	WindBaseDirection      int    `json:"windBaseDirection"`
	WindVariationDirection int    `json:"windVariationDirection"`
}

type DynamicTrackConfig struct {
	SessionStart    int `json:"sessionStart"`
	Randomness      int `json:"randomness"`
	SessionTransfer int `json:"sessionTransfer"`
	LapGain         int `json:"lapGain"`
}

type EntryListItem struct {
	CarID         int    `json:"carId"`
	Model         string `json:"model"`
	Skin          string `json:"skin"`
	DriverName    string `json:"driverName"`
	Team          string `json:"team"`
	GUID          string `json:"guid"`
	Ballast       int    `json:"ballast"`
	Restrictor    int    `json:"restrictor"`
	SpectatorMode int    `json:"spectatorMode"`
	FixedSetup    string `json:"fixedSetup"`
}

type ExtraCfg struct {
	MinimumCspVersion  int    `json:"minimumCspVersion"`
	UseSteamAuth       bool   `json:"useSteamAuth"`
	EnableWeatherFx    bool   `json:"enableWeatherFx"`
	EnableRealTime     bool   `json:"enableRealTime"`
	EnableAi           bool   `json:"enableAi"`
	EnableCarReset     bool   `json:"enableCarReset"`
	EnableGlobalDrs    bool   `json:"enableGlobalDrs"`
	EnableUnlimitedP2p bool   `json:"enableUnlimitedP2p"`
	ForceLights        bool   `json:"forceLights"`
	ServerDescription  string `json:"serverDescription"`
}

func defaultServerFullConfig() ServerFullConfig {
	return ServerFullConfig{
		Server: ServerMainConfig{
			Name:                "AC Hub Server",
			MaxClients:          18,
			UDPPort:             9600,
			TCPPort:             9600,
			HTTPPort:            8081,
			Cars:                []string{},
			SunAngle:            48,
			FuelRate:            100,
			TyreWearRate:        100,
			AllowedTyresOut:     3,
			ABSAllowed:          1,
			TCAllowed:           1,
			TyreBlanketsAllowed: 1,
			ForceVirtualMirror:  1,
			PickupModeEnabled:   1,
			LoopMode:            1,
			RaceOverTime:        180,
			ResultScreenTime:    90,
			StartRule:           2,
		},
		Sessions: SessionsConfig{
			Practice: SessionEntryConfig{Enabled: true, Name: "Practice", Time: 60, IsOpen: 1},
			Qualify:  SessionEntryConfig{Enabled: false, Name: "Qualify", Time: 15, IsOpen: 1},
			Race:     SessionEntryConfig{Enabled: false, Name: "Race", Laps: 10, IsOpen: 1, WaitTime: 60},
		},
		Weather: []WeatherConfig{
			{
				Graphics:               "3_clear",
				BaseTemperatureAmbient: 22,
				BaseTemperatureRoad:    28,
				VariationAmbient:       1,
				VariationRoad:          1,
				WindBaseSpeedMax:       5,
				WindVariationDirection: 15,
			},
		},
		DynamicTrack: DynamicTrackConfig{
			SessionStart:    96,
			Randomness:      2,
			SessionTransfer: 90,
			LapGain:         10,
		},
		EntryList: []EntryListItem{},
		ExtraCfg: ExtraCfg{
			MinimumCspVersion:  2651,
			UseSteamAuth:       true,
			EnableWeatherFx:    true,
			EnableGlobalDrs:    true,
			EnableUnlimitedP2p: true,
		},
	}
}

func (m *Manager) cfgDir() string {
	return filepath.Join(m.cfg.ACServerDir, "cfg")
}

func (m *Manager) readServerFullConfig() (ServerFullConfig, error) {
	full := defaultServerFullConfig()
	cfgDir := m.cfgDir()

	if err := readServerCFGIni(filepath.Join(cfgDir, "server_cfg.ini"), &full); err != nil && !os.IsNotExist(err) {
		return full, err
	}
	entryList, err := readEntryListIni(filepath.Join(cfgDir, "entry_list.ini"))
	if err != nil && !os.IsNotExist(err) {
		return full, err
	}
	if entryList != nil {
		full.EntryList = entryList
	}
	if err := readExtraCfgYaml(filepath.Join(cfgDir, "extra_cfg.yml"), &full.ExtraCfg); err != nil && !os.IsNotExist(err) {
		return full, err
	}
	return full, nil
}

func (m *Manager) writeServerFullConfig(full ServerFullConfig) error {
	cfgDir := m.cfgDir()
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		return fmt.Errorf("create cfg dir: %w", err)
	}

	names := []string{"server_cfg.ini", "entry_list.ini", "extra_cfg.yml"}
	origData := make(map[string][]byte, len(names))
	origMode := make(map[string]os.FileMode, len(names))
	origExists := make(map[string]bool, len(names))
	for _, name := range names {
		livePath := filepath.Join(cfgDir, name)
		info, statErr := os.Stat(livePath)
		if statErr == nil {
			data, err := os.ReadFile(livePath)
			if err != nil {
				return fmt.Errorf("read existing %s: %w", name, err)
			}
			origData[name] = data
			origMode[name] = info.Mode().Perm()
			origExists[name] = true
		} else if !os.IsNotExist(statErr) {
			return fmt.Errorf("stat existing %s: %w", name, statErr)
		} else {
			origMode[name] = 0o644
		}
	}

	// Stage all three updated files into temp files inside cfgDir before touching live files or backups.
	staged := make(map[string]string, len(names))
	cleanupStaged := func() {
		for _, p := range staged {
			_ = os.Remove(p)
		}
	}
	for _, name := range names {
		tmp, err := os.CreateTemp(cfgDir, ".achub_stage_"+name+".*.tmp")
		if err != nil {
			cleanupStaged()
			return fmt.Errorf("create stage file for %s: %w", name, err)
		}
		tmpPath := tmp.Name()
		if origExists[name] {
			if _, wErr := tmp.Write(origData[name]); wErr != nil {
				_ = tmp.Close()
				_ = os.Remove(tmpPath)
				cleanupStaged()
				return fmt.Errorf("seed stage file for %s: %w", name, wErr)
			}
		}
		if err := tmp.Close(); err != nil {
			_ = os.Remove(tmpPath)
			cleanupStaged()
			return fmt.Errorf("close stage file for %s: %w", name, err)
		}
		staged[name] = tmpPath
	}

	pluginAddr, pluginLocalPort := m.pluginEndpoints()
	if err := writeServerCFGIni(staged["server_cfg.ini"], full, pluginAddr, pluginLocalPort); err != nil {
		cleanupStaged()
		return err
	}
	if err := writeEntryListIni(staged["entry_list.ini"], full.EntryList); err != nil {
		cleanupStaged()
		return err
	}
	if err := writeExtraCfgYaml(staged["extra_cfg.yml"], full.ExtraCfg); err != nil {
		cleanupStaged()
		return err
	}

	// Restore target file permissions (CreateTemp defaults to 0600 on Linux).
	for _, name := range names {
		mode := origMode[name]
		if mode == 0 {
			mode = 0o644
		}
		if err := os.Chmod(staged[name], mode); err != nil {
			cleanupStaged()
			return fmt.Errorf("chmod stage file for %s: %w", name, err)
		}
	}

	// Only after all three staged files succeed, snapshot the clean pre-write state to cfg.achub_prev.
	if err := writeCfgSnapshot(m.cfg.ACServerDir, names, origData, origExists); err != nil {
		cleanupStaged()
		return fmt.Errorf("backup cfg files: %w", err)
	}

	// Rename-based swap with reverse rename rollback if any file fails to commit.
	origBackupPath := make(map[string]string, len(names))
	swapped := make([]string, 0, len(names))
	rollback := func(cause error) error {
		cleanupStaged()
		var rbErrs []string
		for i := len(swapped) - 1; i >= 0; i-- {
			prevName := swapped[i]
			prevDst := filepath.Join(cfgDir, prevName)
			if bkPath, hadOrig := origBackupPath[prevName]; hadOrig {
				if err := os.Rename(bkPath, prevDst); err != nil {
					rbErrs = append(rbErrs, fmt.Sprintf("restore %s from %s: %v", prevName, bkPath, err))
				}
			} else {
				if err := os.Remove(prevDst); err != nil && !os.IsNotExist(err) {
					rbErrs = append(rbErrs, fmt.Sprintf("remove new %s: %v", prevName, err))
				}
			}
		}
		if len(rbErrs) > 0 {
			return fmt.Errorf("%w (rollback errors: %s; clean backup in %s)", cause, strings.Join(rbErrs, "; "), filepath.Join(m.cfg.ACServerDir, "cfg.achub_prev"))
		}
		return cause
	}

	for _, name := range names {
		dst := filepath.Join(cfgDir, name)
		if origExists[name] {
			bk := filepath.Join(cfgDir, fmt.Sprintf(".achub_orig_%s.%d.tmp", name, os.Getpid()))
			if err := os.Rename(dst, bk); err != nil {
				return rollback(fmt.Errorf("move original %s aside: %w", name, err))
			}
			origBackupPath[name] = bk
		}
		if err := os.Rename(staged[name], dst); err != nil {
			// Restore current file's moved-aside original immediately before rolling back prior swapped files.
			if bk, ok := origBackupPath[name]; ok {
				_ = os.Rename(bk, dst)
				delete(origBackupPath, name)
			}
			return rollback(fmt.Errorf("commit %s: %w", name, err))
		}
		delete(staged, name)
		swapped = append(swapped, name)
	}

	for _, bk := range origBackupPath {
		_ = os.Remove(bk)
	}
	return nil
}

func writeCfgSnapshot(acServerDir string, names []string, origData map[string][]byte, origExists map[string]bool) error {
	prevDir := filepath.Join(acServerDir, "cfg.achub_prev")
	createdDir := false
	for _, name := range names {
		if !origExists[name] {
			continue
		}
		if !createdDir {
			if err := os.MkdirAll(prevDir, 0o755); err != nil {
				return err
			}
			createdDir = true
		}
		if err := os.WriteFile(filepath.Join(prevDir, name), origData[name], 0o644); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) pluginEndpoints() (addr string, localPort string) {
	addr = "127.0.0.1:12000"
	if listen := strings.TrimSpace(m.cfg.Plugin.Listen); listen != "" {
		host, port, err := net.SplitHostPort(listen)
		if err == nil && port != "" {
			if host == "" || host == "0.0.0.0" || host == "::" {
				host = "127.0.0.1"
			}
			addr = net.JoinHostPort(host, port)
		}
	}

	localPort = "11000"
	if send := strings.TrimSpace(m.cfg.Plugin.Send); send != "" {
		if _, port, err := net.SplitHostPort(send); err == nil && port != "" {
			localPort = port
		}
	}
	return addr, localPort
}

func loadINI(path string) (*ini.File, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	return ini.LoadSources(ini.LoadOptions{
		IgnoreInlineComment: true,
		SkipUnrecognizableLines: true,
	}, path)
}

func readServerCFGIni(path string, full *ServerFullConfig) error {
	f, err := loadINI(path)
	if err != nil {
		return err
	}

	sec := f.Section("SERVER")
	s := &full.Server
	if sec.HasKey("NAME") {
		s.Name = sec.Key("NAME").String()
	}
	if sec.HasKey("PASSWORD") {
		s.Password = sec.Key("PASSWORD").String()
	}
	if sec.HasKey("ADMIN_PASSWORD") {
		s.AdminPassword = sec.Key("ADMIN_PASSWORD").String()
	}
	if sec.HasKey("MAX_CLIENTS") {
		s.MaxClients, _ = sec.Key("MAX_CLIENTS").Int()
	}
	if sec.HasKey("UDP_PORT") {
		s.UDPPort, _ = sec.Key("UDP_PORT").Int()
	}
	if sec.HasKey("TCP_PORT") {
		s.TCPPort, _ = sec.Key("TCP_PORT").Int()
	}
	if sec.HasKey("HTTP_PORT") {
		s.HTTPPort, _ = sec.Key("HTTP_PORT").Int()
	}
	if sec.HasKey("TRACK") {
		s.Track = sec.Key("TRACK").String()
	}
	if sec.HasKey("CONFIG_TRACK") {
		s.ConfigTrack = sec.Key("CONFIG_TRACK").String()
	}
	if sec.HasKey("CARS") {
		rawCars := sec.Key("CARS").String()
		cars := make([]string, 0)
		for _, part := range strings.Split(rawCars, ";") {
			part = strings.TrimSpace(part)
			if part != "" {
				cars = append(cars, part)
			}
		}
		s.Cars = cars
	}
	if sec.HasKey("SUN_ANGLE") {
		s.SunAngle, _ = sec.Key("SUN_ANGLE").Int()
	}
	if sec.HasKey("TIME_OF_DAY_MULT") {
		s.TimeOfDayMult, _ = sec.Key("TIME_OF_DAY_MULT").Float64()
	}
	if sec.HasKey("LEGAL_TYRES") {
		s.LegalTyres = sec.Key("LEGAL_TYRES").String()
	}
	if sec.HasKey("FUEL_RATE") {
		s.FuelRate, _ = sec.Key("FUEL_RATE").Int()
	}
	if sec.HasKey("DAMAGE_MULTIPLIER") {
		s.DamageMultiplier, _ = sec.Key("DAMAGE_MULTIPLIER").Int()
	}
	if sec.HasKey("TYRE_WEAR_RATE") {
		s.TyreWearRate, _ = sec.Key("TYRE_WEAR_RATE").Int()
	}
	if sec.HasKey("ALLOWED_TYRES_OUT") {
		s.AllowedTyresOut, _ = sec.Key("ALLOWED_TYRES_OUT").Int()
	}
	if sec.HasKey("ABS_ALLOWED") {
		s.ABSAllowed, _ = sec.Key("ABS_ALLOWED").Int()
	}
	if sec.HasKey("TC_ALLOWED") {
		s.TCAllowed, _ = sec.Key("TC_ALLOWED").Int()
	}
	if sec.HasKey("STABILITY_ALLOWED") {
		s.StabilityAllowed, _ = sec.Key("STABILITY_ALLOWED").Int()
	}
	if sec.HasKey("AUTOCLUTCH_ALLOWED") {
		s.AutoclutchAllowed, _ = sec.Key("AUTOCLUTCH_ALLOWED").Int()
	}
	if sec.HasKey("TYRE_BLANKETS_ALLOWED") {
		s.TyreBlanketsAllowed, _ = sec.Key("TYRE_BLANKETS_ALLOWED").Int()
	}
	if sec.HasKey("FORCE_VIRTUAL_MIRROR") {
		s.ForceVirtualMirror, _ = sec.Key("FORCE_VIRTUAL_MIRROR").Int()
	}
	if sec.HasKey("PICKUP_MODE_ENABLED") {
		s.PickupModeEnabled, _ = sec.Key("PICKUP_MODE_ENABLED").Int()
	}
	if sec.HasKey("LOCKED_ENTRY_LIST") {
		s.LockedEntryList, _ = sec.Key("LOCKED_ENTRY_LIST").Int()
	}
	if sec.HasKey("LOOP_MODE") {
		s.LoopMode, _ = sec.Key("LOOP_MODE").Int()
	}
	if sec.HasKey("WELCOME_MESSAGE") {
		s.WelcomeMessage = sec.Key("WELCOME_MESSAGE").String()
	}
	if sec.HasKey("RACE_OVER_TIME") {
		s.RaceOverTime, _ = sec.Key("RACE_OVER_TIME").Int()
	}
	if sec.HasKey("RESULT_SCREEN_TIME") {
		s.ResultScreenTime, _ = sec.Key("RESULT_SCREEN_TIME").Int()
	}
	if sec.HasKey("START_RULE") {
		s.StartRule, _ = sec.Key("START_RULE").Int()
	}

	readSessionSection := func(secName string, defaultName string) SessionEntryConfig {
		cfg := SessionEntryConfig{Enabled: false, Name: defaultName, IsOpen: 1}
		sSec, err := f.GetSection(secName)
		if err != nil {
			return cfg
		}
		cfg.Enabled = true
		if sSec.HasKey("NAME") {
			cfg.Name = sSec.Key("NAME").String()
		}
		if sSec.HasKey("TIME") {
			cfg.Time, _ = sSec.Key("TIME").Int()
		}
		if sSec.HasKey("LAPS") {
			cfg.Laps, _ = sSec.Key("LAPS").Int()
		}
		if sSec.HasKey("IS_OPEN") {
			cfg.IsOpen, _ = sSec.Key("IS_OPEN").Int()
		}
		if sSec.HasKey("WAIT_TIME") {
			cfg.WaitTime, _ = sSec.Key("WAIT_TIME").Int()
		}
		return cfg
	}

	full.Sessions.Practice = readSessionSection("PRACTICE", "Practice")
	full.Sessions.Qualify = readSessionSection("QUALIFY", "Qualify")
	full.Sessions.Race = readSessionSection("RACE", "Race")

	weathers := make([]WeatherConfig, 0)
	for i := 0; ; i++ {
		wSec, err := f.GetSection(fmt.Sprintf("WEATHER_%d", i))
		if err != nil {
			break
		}
		w := WeatherConfig{}
		if wSec.HasKey("GRAPHICS") {
			w.Graphics = wSec.Key("GRAPHICS").String()
		}
		if wSec.HasKey("BASE_TEMPERATURE_AMBIENT") {
			w.BaseTemperatureAmbient, _ = wSec.Key("BASE_TEMPERATURE_AMBIENT").Int()
		}
		if wSec.HasKey("BASE_TEMPERATURE_ROAD") {
			w.BaseTemperatureRoad, _ = wSec.Key("BASE_TEMPERATURE_ROAD").Int()
		}
		if wSec.HasKey("VARIATION_AMBIENT") {
			w.VariationAmbient, _ = wSec.Key("VARIATION_AMBIENT").Int()
		}
		if wSec.HasKey("VARIATION_ROAD") {
			w.VariationRoad, _ = wSec.Key("VARIATION_ROAD").Int()
		}
		if wSec.HasKey("WIND_BASE_SPEED_MIN") {
			w.WindBaseSpeedMin, _ = wSec.Key("WIND_BASE_SPEED_MIN").Int()
		}
		if wSec.HasKey("WIND_BASE_SPEED_MAX") {
			w.WindBaseSpeedMax, _ = wSec.Key("WIND_BASE_SPEED_MAX").Int()
		}
		if wSec.HasKey("WIND_BASE_DIRECTION") {
			w.WindBaseDirection, _ = wSec.Key("WIND_BASE_DIRECTION").Int()
		}
		if wSec.HasKey("WIND_VARIATION_DIRECTION") {
			w.WindVariationDirection, _ = wSec.Key("WIND_VARIATION_DIRECTION").Int()
		}
		weathers = append(weathers, w)
	}
	if len(weathers) > 0 {
		full.Weather = weathers
	}

	if dtSec, err := f.GetSection("DYNAMIC_TRACK"); err == nil {
		if dtSec.HasKey("SESSION_START") {
			full.DynamicTrack.SessionStart, _ = dtSec.Key("SESSION_START").Int()
		}
		if dtSec.HasKey("RANDOMNESS") {
			full.DynamicTrack.Randomness, _ = dtSec.Key("RANDOMNESS").Int()
		}
		if dtSec.HasKey("SESSION_TRANSFER") {
			full.DynamicTrack.SessionTransfer, _ = dtSec.Key("SESSION_TRANSFER").Int()
		}
		if dtSec.HasKey("LAP_GAIN") {
			full.DynamicTrack.LapGain, _ = dtSec.Key("LAP_GAIN").Int()
		}
	}

	return nil
}

func writeServerCFGIni(path string, full ServerFullConfig, pluginAddr, pluginLocalPort string) error {
	f, err := loadINI(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		f = ini.Empty()
	}

	sec := f.Section("SERVER")
	s := full.Server
	setKey := func(section *ini.Section, key, val string) {
		section.Key(key).SetValue(val)
	}

	setKey(sec, "NAME", s.Name)
	setKey(sec, "CARS", strings.Join(s.Cars, ";"))
	setKey(sec, "CONFIG_TRACK", s.ConfigTrack)
	setKey(sec, "TRACK", s.Track)
	setKey(sec, "SUN_ANGLE", strconv.Itoa(s.SunAngle))
	setKey(sec, "PASSWORD", s.Password)
	setKey(sec, "ADMIN_PASSWORD", s.AdminPassword)
	setKey(sec, "UDP_PORT", strconv.Itoa(s.UDPPort))
	setKey(sec, "TCP_PORT", strconv.Itoa(s.TCPPort))
	setKey(sec, "HTTP_PORT", strconv.Itoa(s.HTTPPort))
	setKey(sec, "MAX_CLIENTS", strconv.Itoa(s.MaxClients))
	setKey(sec, "RACE_OVER_TIME", strconv.Itoa(s.RaceOverTime))
	setKey(sec, "ALLOWED_TYRES_OUT", strconv.Itoa(s.AllowedTyresOut))
	setKey(sec, "UDP_PLUGIN_LOCAL_PORT", pluginLocalPort)
	setKey(sec, "UDP_PLUGIN_ADDRESS", pluginAddr)
	setKey(sec, "LOOP_MODE", strconv.Itoa(s.LoopMode))
	setKey(sec, "PICKUP_MODE_ENABLED", strconv.Itoa(s.PickupModeEnabled))
	setKey(sec, "LOCKED_ENTRY_LIST", strconv.Itoa(s.LockedEntryList))
	setKey(sec, "FUEL_RATE", strconv.Itoa(s.FuelRate))
	setKey(sec, "DAMAGE_MULTIPLIER", strconv.Itoa(s.DamageMultiplier))
	setKey(sec, "TYRE_WEAR_RATE", strconv.Itoa(s.TyreWearRate))
	setKey(sec, "ABS_ALLOWED", strconv.Itoa(s.ABSAllowed))
	setKey(sec, "TC_ALLOWED", strconv.Itoa(s.TCAllowed))
	setKey(sec, "STABILITY_ALLOWED", strconv.Itoa(s.StabilityAllowed))
	setKey(sec, "AUTOCLUTCH_ALLOWED", strconv.Itoa(s.AutoclutchAllowed))
	setKey(sec, "TYRE_BLANKETS_ALLOWED", strconv.Itoa(s.TyreBlanketsAllowed))
	setKey(sec, "FORCE_VIRTUAL_MIRROR", strconv.Itoa(s.ForceVirtualMirror))
	setKey(sec, "LEGAL_TYRES", s.LegalTyres)
	setKey(sec, "WELCOME_MESSAGE", s.WelcomeMessage)
	setKey(sec, "RESULT_SCREEN_TIME", strconv.Itoa(s.ResultScreenTime))
	setKey(sec, "START_RULE", strconv.Itoa(s.StartRule))
	setKey(sec, "TIME_OF_DAY_MULT", strconv.FormatFloat(s.TimeOfDayMult, 'f', -1, 64))

	writeSessionSection := func(secName string, cfg SessionEntryConfig) {
		if !cfg.Enabled {
			f.DeleteSection(secName)
			return
		}
		sSec := f.Section(secName)
		setKey(sSec, "NAME", cfg.Name)
		setKey(sSec, "TIME", strconv.Itoa(cfg.Time))
		setKey(sSec, "LAPS", strconv.Itoa(cfg.Laps))
		setKey(sSec, "IS_OPEN", strconv.Itoa(cfg.IsOpen))
		setKey(sSec, "WAIT_TIME", strconv.Itoa(cfg.WaitTime))
	}

	writeSessionSection("PRACTICE", full.Sessions.Practice)
	writeSessionSection("QUALIFY", full.Sessions.Qualify)
	writeSessionSection("RACE", full.Sessions.Race)

	for _, existing := range f.Sections() {
		if strings.HasPrefix(existing.Name(), "WEATHER_") {
			f.DeleteSection(existing.Name())
		}
	}
	for i, w := range full.Weather {
		wSec := f.Section(fmt.Sprintf("WEATHER_%d", i))
		setKey(wSec, "GRAPHICS", w.Graphics)
		setKey(wSec, "BASE_TEMPERATURE_AMBIENT", strconv.Itoa(w.BaseTemperatureAmbient))
		setKey(wSec, "BASE_TEMPERATURE_ROAD", strconv.Itoa(w.BaseTemperatureRoad))
		setKey(wSec, "VARIATION_AMBIENT", strconv.Itoa(w.VariationAmbient))
		setKey(wSec, "VARIATION_ROAD", strconv.Itoa(w.VariationRoad))
		setKey(wSec, "WIND_BASE_SPEED_MIN", strconv.Itoa(w.WindBaseSpeedMin))
		setKey(wSec, "WIND_BASE_SPEED_MAX", strconv.Itoa(w.WindBaseSpeedMax))
		setKey(wSec, "WIND_BASE_DIRECTION", strconv.Itoa(w.WindBaseDirection))
		setKey(wSec, "WIND_VARIATION_DIRECTION", strconv.Itoa(w.WindVariationDirection))
	}

	dtSec := f.Section("DYNAMIC_TRACK")
	setKey(dtSec, "SESSION_START", strconv.Itoa(full.DynamicTrack.SessionStart))
	setKey(dtSec, "RANDOMNESS", strconv.Itoa(full.DynamicTrack.Randomness))
	setKey(dtSec, "SESSION_TRANSFER", strconv.Itoa(full.DynamicTrack.SessionTransfer))
	setKey(dtSec, "LAP_GAIN", strconv.Itoa(full.DynamicTrack.LapGain))

	var buf bytes.Buffer
	if _, err := f.WriteTo(&buf); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func readEntryListIni(path string) ([]EntryListItem, error) {
	f, err := loadINI(path)
	if err != nil {
		return nil, err
	}

	type carSection struct {
		id  int
		sec *ini.Section
	}
	var sections []carSection
	for _, sec := range f.Sections() {
		if !strings.HasPrefix(sec.Name(), "CAR_") {
			continue
		}
		idStr := strings.TrimPrefix(sec.Name(), "CAR_")
		id, err := strconv.Atoi(idStr)
		if err != nil {
			continue
		}
		sections = append(sections, carSection{id: id, sec: sec})
	}
	sort.Slice(sections, func(i, j int) bool {
		return sections[i].id < sections[j].id
	})

	items := make([]EntryListItem, 0, len(sections))
	for _, cs := range sections {
		sec := cs.sec
		item := EntryListItem{
			CarID:      cs.id,
			Model:      sec.Key("MODEL").String(),
			Skin:       sec.Key("SKIN").String(),
			DriverName: sec.Key("DRIVERNAME").String(),
			Team:       sec.Key("TEAM").String(),
			GUID:       sec.Key("GUID").String(),
			FixedSetup: sec.Key("FIXED_SETUP").String(),
		}
		item.Ballast, _ = sec.Key("BALLAST").Int()
		item.Restrictor, _ = sec.Key("RESTRICTOR").Int()
		item.SpectatorMode, _ = sec.Key("SPECTATOR_MODE").Int()
		items = append(items, item)
	}
	return items, nil
}

func writeEntryListIni(path string, items []EntryListItem) error {
	f := ini.Empty()
	for i, item := range items {
		sec := f.Section(fmt.Sprintf("CAR_%d", i))
		sec.Key("MODEL").SetValue(item.Model)
		sec.Key("SKIN").SetValue(item.Skin)
		sec.Key("SPECTATOR_MODE").SetValue(strconv.Itoa(item.SpectatorMode))
		sec.Key("DRIVERNAME").SetValue(item.DriverName)
		sec.Key("TEAM").SetValue(item.Team)
		sec.Key("GUID").SetValue(item.GUID)
		sec.Key("BALLAST").SetValue(strconv.Itoa(item.Ballast))
		sec.Key("RESTRICTOR").SetValue(strconv.Itoa(item.Restrictor))
		sec.Key("FIXED_SETUP").SetValue(item.FixedSetup)
	}
	var buf bytes.Buffer
	if _, err := f.WriteTo(&buf); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func readExtraCfgYaml(path string, dst *ExtraCfg) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return err
	}
	root := documentMapping(&doc)
	if root == nil {
		return nil
	}

	if v := getMappingValue(root, "MinimumCSPVersion"); v != nil {
		_ = v.Decode(&dst.MinimumCspVersion)
	}
	if v := getMappingValue(root, "UseSteamAuth"); v != nil {
		_ = v.Decode(&dst.UseSteamAuth)
	}
	if v := getMappingValue(root, "EnableWeatherFx"); v != nil {
		_ = v.Decode(&dst.EnableWeatherFx)
	}
	if v := getMappingValue(root, "EnableRealTime"); v != nil {
		_ = v.Decode(&dst.EnableRealTime)
	}
	if v := getMappingValue(root, "EnableAi"); v != nil {
		_ = v.Decode(&dst.EnableAi)
	}
	if v := getMappingValue(root, "EnableCarReset"); v != nil {
		_ = v.Decode(&dst.EnableCarReset)
	}
	if v := getMappingValue(root, "EnableGlobalDrs"); v != nil {
		_ = v.Decode(&dst.EnableGlobalDrs)
	}
	if v := getMappingValue(root, "EnableUnlimitedP2P"); v != nil {
		_ = v.Decode(&dst.EnableUnlimitedP2p)
	}
	if v := getMappingValue(root, "ForceLights"); v != nil {
		_ = v.Decode(&dst.ForceLights)
	}
	if v := getMappingValue(root, "ServerDescription"); v != nil {
		_ = v.Decode(&dst.ServerDescription)
	}
	return nil
}

func writeExtraCfgYaml(path string, extra ExtraCfg) error {
	var doc yaml.Node
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if len(bytes.TrimSpace(data)) > 0 {
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return err
		}
	}

	root := ensureDocumentMapping(&doc)
	setScalarValue(root, "MinimumCSPVersion", extra.MinimumCspVersion)
	setScalarValue(root, "UseSteamAuth", extra.UseSteamAuth)
	setScalarValue(root, "EnableWeatherFx", extra.EnableWeatherFx)
	setScalarValue(root, "EnableRealTime", extra.EnableRealTime)
	setScalarValue(root, "EnableAi", extra.EnableAi)
	setScalarValue(root, "EnableCarReset", extra.EnableCarReset)
	setScalarValue(root, "EnableGlobalDrs", extra.EnableGlobalDrs)
	setScalarValue(root, "EnableUnlimitedP2P", extra.EnableUnlimitedP2p)
	setScalarValue(root, "ForceLights", extra.ForceLights)
	setScalarValue(root, "ServerDescription", extra.ServerDescription)

	// Force AssettoServer compatibility keys required by AC Hub.
	setScalarValue(root, "EnableLegacyPluginInterface", true)
	ignoreMap := ensureSubMapping(root, "IgnoreConfigurationErrors")
	setScalarValue(ignoreMap, "MissingCarChecksums", true)

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return err
	}
	if err := enc.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func documentMapping(doc *yaml.Node) *yaml.Node {
	if doc == nil {
		return nil
	}
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 && doc.Content[0].Kind == yaml.MappingNode {
		return doc.Content[0]
	}
	if doc.Kind == yaml.MappingNode {
		return doc
	}
	return nil
}

func ensureDocumentMapping(doc *yaml.Node) *yaml.Node {
	if m := documentMapping(doc); m != nil {
		return m
	}
	doc.Kind = yaml.DocumentNode
	mapping := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	doc.Content = []*yaml.Node{mapping}
	return mapping
}

func getMappingValue(mapping *yaml.Node, key string) *yaml.Node {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if strings.EqualFold(mapping.Content[i].Value, key) {
			return mapping.Content[i+1]
		}
	}
	return nil
}

func setScalarValue(mapping *yaml.Node, key string, val any) {
	var encoded yaml.Node
	if err := encoded.Encode(val); err != nil {
		return
	}
	found := false
	cleaned := make([]*yaml.Node, 0, len(mapping.Content)+2)
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		kNode := mapping.Content[i]
		vNode := mapping.Content[i+1]
		if strings.EqualFold(kNode.Value, key) {
			if !found {
				found = true
				kNode.Value = key
				encoded.HeadComment = vNode.HeadComment
				encoded.LineComment = vNode.LineComment
				cleaned = append(cleaned, kNode, &encoded)
			}
			// Drop any duplicate case-variant keys at the same mapping level.
			continue
		}
		cleaned = append(cleaned, kNode, vNode)
	}
	if !found {
		cleaned = append(cleaned,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
			&encoded,
		)
	}
	mapping.Content = cleaned
}

func ensureSubMapping(mapping *yaml.Node, key string) *yaml.Node {
	var result *yaml.Node
	cleaned := make([]*yaml.Node, 0, len(mapping.Content)+2)
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		kNode := mapping.Content[i]
		vNode := mapping.Content[i+1]
		if strings.EqualFold(kNode.Value, key) {
			if result == nil {
				kNode.Value = key
				if vNode.Kind == yaml.MappingNode {
					result = vNode
				} else {
					result = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
				}
				cleaned = append(cleaned, kNode, result)
			}
			continue
		}
		cleaned = append(cleaned, kNode, vNode)
	}
	if result == nil {
		result = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		cleaned = append(cleaned,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
			result,
		)
	}
	mapping.Content = cleaned
	return result
}

func (m *Manager) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	m.cfgMu.Lock()
	full, err := m.readServerFullConfig()
	m.cfgMu.Unlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, full)
}

func (m *Manager) handlePutConfig(w http.ResponseWriter, r *http.Request) {
	var full ServerFullConfig
	if err := decodeJSON(r, &full); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	if full.Server.Cars == nil {
		full.Server.Cars = []string{}
	}
	if full.Weather == nil {
		full.Weather = []WeatherConfig{}
	}
	if full.EntryList == nil {
		full.EntryList = []EntryListItem{}
	}

	m.cfgMu.Lock()
	defer m.cfgMu.Unlock()

	if err := m.validateServerFullConfig(full); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := m.writeServerFullConfig(full); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, full)
}

func (m *Manager) validateServerFullConfig(full ServerFullConfig) error {
	if len(full.Server.Cars) == 0 {
		return fmt.Errorf("可选车型列表不能为空")
	}
	carSet := make(map[string]bool, len(full.Server.Cars))
	for _, c := range full.Server.Cars {
		if strings.TrimSpace(c) == "" {
			return fmt.Errorf("可选车型列表包含空车型名称")
		}
		carSet[c] = true
	}

	if full.Server.MaxClients <= 0 {
		return fmt.Errorf("最大人数 (maxClients) 必须大于 0")
	}
	if len(full.EntryList) == 0 {
		return fmt.Errorf("Entry List 不能为空")
	}

	for i, item := range full.EntryList {
		if strings.TrimSpace(item.Model) == "" {
			return fmt.Errorf("Entry List 第 %d 项的车型不能为空", i+1)
		}
		if !carSet[item.Model] {
			return fmt.Errorf("Entry List 第 %d 项的车型 %q 未在可选车型列表中", i+1, item.Model)
		}
	}

	contentDir := filepath.Join(m.cfg.ACServerDir, "content")
	if !dirExists(contentDir) {
		return nil
	}

	trackLabel := full.Server.Track
	if full.Server.ConfigTrack != "" {
		trackLabel = fmt.Sprintf("%s (布局 %s)", full.Server.Track, full.Server.ConfigTrack)
	}
	if full.Server.Track == "" {
		return fmt.Errorf("赛道不能为空")
	}

	tracks := scanTracks(filepath.Join(contentDir, "tracks"))
	var matchedTrack *contentTrack
	for i := range tracks {
		if tracks[i].Track == full.Server.Track && tracks[i].Layout == full.Server.ConfigTrack {
			matchedTrack = &tracks[i]
			break
		}
	}
	if matchedTrack == nil || !matchedTrack.Ready {
		return fmt.Errorf("赛道 %s 缺少服务端数据，无法启动", trackLabel)
	}

	carsDir := filepath.Join(contentDir, "cars")
	for _, model := range full.Server.Cars {
		if !isSafePathSegment(model) {
			return fmt.Errorf("车型 %q 名称不合法", model)
		}
		if !dirExists(filepath.Join(carsDir, model)) {
			return fmt.Errorf("车型 %q 在 content/cars 中不存在", model)
		}
	}

	return nil
}
