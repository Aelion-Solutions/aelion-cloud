package aero

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

// moduleReportTTL covers three missed pushes; Aero sends one at least every 30 s.
const moduleReportTTL = 95 * time.Second

const (
	maxReportedModules  = 64
	maxModuleReasonLen  = 256
	maxModuleVersionLen = 64
)

var reportedModuleStates = map[string]bool{
	"loaded": true, "missing": true, "hash_mismatch": true, "skipped": true, "failed": true,
}

// ReportedModule is the state of one module as Aero sees it.
type ReportedModule struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	State   string `json:"state"`
	Reason  string `json:"reason,omitempty"`
}

// ModuleReport is the module part of a self-status push.
type ModuleReport struct {
	AeroVersion string           `json:"aeroVersion"`
	ModuleAPI   int              `json:"moduleApi"`
	Modules     []ReportedModule `json:"modules"`
	Error       string           `json:"error,omitempty"`
	ReportedAt  string           `json:"reportedAt"`
}

func moduleReportKey(serverID string) string { return "aero:modules:" + serverID }

// ParseModuleReport reads the module fields of a push. It returns nil when the
// push has none, which means that the module loader is off.
func ParseModuleReport(raw map[string]any) *ModuleReport {
	list, hasModules := raw["modules"].([]any)
	loadError, hasError := raw["modulesError"].(string)
	if !hasModules && !hasError {
		return nil
	}
	text := func(m map[string]any, key string, limit int) string {
		s, _ := m[key].(string)
		return sanitizeBoundedControlString(s, limit)
	}
	api, _ := raw["moduleApi"].(float64)
	report := &ModuleReport{
		AeroVersion: text(raw, "aeroVersion", maxModuleVersionLen),
		ModuleAPI:   int(api),
		Modules:     []ReportedModule{},
		Error:       sanitizeBoundedControlString(loadError, maxModuleReasonLen),
	}
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok || len(report.Modules) == maxReportedModules {
			continue
		}
		entry := ReportedModule{
			ID: text(m, "id", 64), Version: text(m, "version", maxModuleVersionLen),
			State: strings.ToLower(text(m, "state", 32)), Reason: text(m, "reason", maxModuleReasonLen),
		}
		if entry.ID == "" {
			continue
		}
		if !reportedModuleStates[entry.State] {
			entry.State = "failed"
		}
		report.Modules = append(report.Modules, entry)
	}
	return report
}

// RecordModuleReport stores the report of a push. Nothing is carried over from
// earlier pushes: a push without module fields removes the last report.
func (s *Service) RecordModuleReport(ctx context.Context, serverID string, report *ModuleReport) {
	if serverID == "" || s.redis == nil {
		return
	}
	if report == nil {
		s.redis.Del(ctx, moduleReportKey(serverID))
		return
	}
	report.ReportedAt = time.Now().UTC().Format(time.RFC3339)
	if raw, err := json.Marshal(report); err == nil {
		s.redis.Set(ctx, moduleReportKey(serverID), raw, moduleReportTTL)
	}
}

// ModuleReports returns the current reports by server id. Servers without one are left out.
func (s *Service) ModuleReports(ctx context.Context, serverIDs ...string) map[string]*ModuleReport {
	out := map[string]*ModuleReport{}
	if s == nil || s.redis == nil || len(serverIDs) == 0 {
		return out
	}
	keys := make([]string, len(serverIDs))
	for i, id := range serverIDs {
		keys[i] = moduleReportKey(id)
	}
	values, err := s.redis.MGet(ctx, keys...).Result()
	if err != nil {
		return out
	}
	for i, value := range values {
		raw, ok := value.(string)
		if !ok {
			continue
		}
		var report ModuleReport
		if json.Unmarshal([]byte(raw), &report) == nil {
			out[serverIDs[i]] = &report
		}
	}
	return out
}
