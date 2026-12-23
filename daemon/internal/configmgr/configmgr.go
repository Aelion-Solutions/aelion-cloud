package configmgr

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"google.golang.org/protobuf/encoding/protojson"
)

type Manager struct {
	mu            sync.RWMutex
	configPath    string
	currentConfig *cloudv2.NodeRemoteConfig
	lastFetch     *time.Time
}

var Default = &Manager{}

var protoJSONUnmarshal = protojson.UnmarshalOptions{DiscardUnknown: true}

func (m *Manager) Initialize(dataDir string) error {
	m.configPath = filepath.Join(dataDir, "remote-config.ae")
	data, err := os.ReadFile(m.configPath)
	if err != nil {
		if os.IsNotExist(err) {
			log.Debug("no cached remote configuration found")
			return nil
		}
		return err
	}
	var cfg cloudv2.NodeRemoteConfig
	if err := protoJSONUnmarshal.Unmarshal(data, &cfg); err != nil {
		return err
	}
	m.currentConfig = &cfg
	log.Info("loaded cached remote configuration")
	// Rewrite legacy @bufbuild/protobuf JSON ($typeName fields) in Go protojson format.
	if err := m.saveLocked(); err != nil {
		log.Warn("failed to migrate cached remote configuration", "err", err)
	}
	return nil
}

func (m *Manager) GetConfig() *cloudv2.NodeRemoteConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.currentConfig
}

type ApplyResult struct {
	Changed         bool
	RestartRequired bool
}

func (m *Manager) ApplyConfig(newConfig *cloudv2.NodeRemoteConfig) (ApplyResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var result ApplyResult
	prev := m.currentConfig
	prevJSON, _ := protojson.Marshal(prev)
	newJSON, _ := protojson.Marshal(newConfig)
	if string(prevJSON) != string(newJSON) {
		result.Changed = true
	}

	m.currentConfig = newConfig
	now := time.Now()
	m.lastFetch = &now

	if err := m.saveLocked(); err != nil {
		return result, err
	}
	if result.Changed {
		log.Info("remote configuration updated", "version", newConfig.GetVersion())
	}
	return result, nil
}

func (m *Manager) saveLocked() error {
	if m.configPath == "" {
		log.Warn("config path not set, cannot save")
		return nil
	}
	if m.currentConfig == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(m.configPath), fsperm.Dir); err != nil {
		return err
	}
	fsperm.ChmodDir(filepath.Dir(m.configPath))
	data, err := protojson.MarshalOptions{Indent: "  "}.Marshal(m.currentConfig)
	if err != nil {
		return err
	}
	if err := os.WriteFile(m.configPath, data, fsperm.File); err != nil {
		return err
	}
	fsperm.ChmodFile(m.configPath)
	return nil
}

func (m *Manager) GetLastFetchTime() *time.Time {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.lastFetch
}

type ResourceThresholds struct {
	CPUWarningThreshold    int32
	MemoryWarningThreshold int32
	DiskWarningThreshold   int32
}

func (m *Manager) GetResourceThresholds() ResourceThresholds {
	m.mu.RLock()
	defer m.mu.RUnlock()
	def := ResourceThresholds{CPUWarningThreshold: 80, MemoryWarningThreshold: 85, DiskWarningThreshold: 90}
	if m.currentConfig == nil || m.currentConfig.Resources == nil {
		return def
	}
	r := m.currentConfig.Resources
	if r.CpuWarningThreshold != nil {
		def.CPUWarningThreshold = *r.CpuWarningThreshold
	}
	if r.MemoryWarningThreshold != nil {
		def.MemoryWarningThreshold = *r.MemoryWarningThreshold
	}
	if r.DiskWarningThreshold != nil {
		def.DiskWarningThreshold = *r.DiskWarningThreshold
	}
	return def
}

type HeartbeatConfig struct {
	Interval int32
	Timeout  int32
}

func (m *Manager) GetHeartbeatConfig() HeartbeatConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	def := HeartbeatConfig{Interval: 30000, Timeout: 90000}
	if m.currentConfig == nil || m.currentConfig.Heartbeat == nil {
		return def
	}
	h := m.currentConfig.Heartbeat
	if h.Interval != nil {
		def.Interval = *h.Interval
	}
	if h.Timeout != nil {
		def.Timeout = *h.Timeout
	}
	return def
}

type ConsoleConfig struct {
	BufferSize    int32
	FlushInterval int32
}

func (m *Manager) GetConsoleConfig() ConsoleConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	def := ConsoleConfig{BufferSize: 1000, FlushInterval: 100}
	if m.currentConfig == nil || m.currentConfig.Console == nil {
		return def
	}
	c := m.currentConfig.Console
	if c.BufferSize != nil {
		def.BufferSize = *c.BufferSize
	}
	if c.FlushInterval != nil {
		def.FlushInterval = *c.FlushInterval
	}
	return def
}

type BackupConfig struct {
	AutoBackup bool
	Interval   int32
	MaxBackups int32
	Compress   bool
}

func (m *Manager) GetBackupConfig() BackupConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	def := BackupConfig{Interval: 86400000, MaxBackups: 5, Compress: true}
	if m.currentConfig == nil || m.currentConfig.Backups == nil {
		return def
	}
	b := m.currentConfig.Backups
	if b.AutoBackup != nil {
		def.AutoBackup = *b.AutoBackup
	}
	if b.Interval != nil {
		def.Interval = *b.Interval
	}
	if b.MaxBackups != nil {
		def.MaxBackups = *b.MaxBackups
	}
	if b.Compress != nil {
		def.Compress = *b.Compress
	}
	return def
}

type FeatureFlags struct {
	AutoUpdate        bool
	MetricsCollection bool
	DebugMode         bool
}

func (m *Manager) GetFeatureFlags() FeatureFlags {
	m.mu.RLock()
	defer m.mu.RUnlock()
	def := FeatureFlags{MetricsCollection: true}
	if m.currentConfig == nil || m.currentConfig.Features == nil {
		return def
	}
	f := m.currentConfig.Features
	if f.AutoUpdate != nil {
		def.AutoUpdate = *f.AutoUpdate
	}
	if f.MetricsCollection != nil {
		def.MetricsCollection = *f.MetricsCollection
	}
	if f.DebugMode != nil {
		def.DebugMode = *f.DebugMode
	}
	return def
}

// ExportJSON exports config as generic JSON map (for debugging).
func (m *Manager) ExportJSON() ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.currentConfig == nil {
		return []byte("null"), nil
	}
	raw, err := protojson.Marshal(m.currentConfig)
	if err != nil {
		return nil, err
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	return json.MarshalIndent(v, "", "  ")
}
