package configmgr

import (
	"os"
	"path/filepath"
	"sync"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
	"google.golang.org/protobuf/encoding/protojson"
)

type Manager struct {
	mu            sync.RWMutex
	configPath    string
	currentConfig *cloudv2.NodeRemoteConfig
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
