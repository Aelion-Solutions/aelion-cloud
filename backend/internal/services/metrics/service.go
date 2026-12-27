// Package metrics implements F2 Historical Metrics Persistence (1m raw samples,
// 1h rollups, retention pruning) and Prometheus /metrics exposition.
package metrics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/loops"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ha"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

const (
	CollectInterval = 60 * time.Second
	PruneInterval   = 1 * time.Hour

	RawRetention    = 24 * time.Hour
	HourlyRetention = 30 * 24 * time.Hour

	collectTimeout = 20 * time.Second
	pruneTimeout   = 30 * time.Second
)

// ServerMetricPoint is one data point in GET /api/servers/{id}/metrics.
type ServerMetricPoint struct {
	Timestamp   string   `json:"timestamp"`
	CPUPercent  float64  `json:"cpuPercent"`
	MemoryBytes int64    `json:"memoryBytes"`
	Players     int32    `json:"players"`
	TPS         *float64 `json:"tps,omitempty"`
	MSPT        *float64 `json:"mspt,omitempty"`
}

// ServerMetricsResponse matches the shared REST contract for server metrics.
type ServerMetricsResponse struct {
	Range      string              `json:"range"`
	Resolution string              `json:"resolution"`
	Points     []ServerMetricPoint `json:"points"`
}

// NodeMetricPoint is one data point in GET /api/nodes/{id}/metrics.
type NodeMetricPoint struct {
	Timestamp     string  `json:"timestamp"`
	CPUPercent    float64 `json:"cpuPercent"`
	MemoryUsedMB  int32   `json:"memoryUsedMb"`
	MemoryTotalMB int32   `json:"memoryTotalMb"`
	DiskUsedMB    int64   `json:"diskUsedMb"`
	DiskTotalMB   int64   `json:"diskTotalMb"`
	ServerCount   int32   `json:"serverCount"`
	PlayerCount   int32   `json:"playerCount"`
}

// NodeMetricsResponse matches the shared REST contract for node metrics.
type NodeMetricsResponse struct {
	Range      string            `json:"range"`
	Resolution string            `json:"resolution"`
	Points     []NodeMetricPoint `json:"points"`
}

// FleetMetricPoint is one aggregated fleet-wide data point in GET /api/metrics/fleet.
type FleetMetricPoint struct {
	Timestamp                string   `json:"timestamp"`
	TotalPlayers             int32    `json:"totalPlayers"`
	RunningServers           int32    `json:"runningServers"`
	TotalCPUPercent          float64  `json:"totalCpuPercent"`
	AvgCPUPercent            float64  `json:"avgCpuPercent"`
	TotalMemoryBytes         int64    `json:"totalMemoryBytes"`
	TotalMemoryCapacityBytes int64    `json:"totalMemoryCapacityBytes"`
	AvgTPS                   *float64 `json:"avgTps,omitempty"`
	AvgMSPT                  *float64 `json:"avgMspt,omitempty"`
}

// FleetMetricsResponse matches the shared REST contract for GET /api/metrics/fleet.
type FleetMetricsResponse struct {
	Range      string             `json:"range"`
	Resolution string             `json:"resolution"`
	Points     []FleetMetricPoint `json:"points"`
}

type rangeSpec struct {
	name       string
	resolution string
	duration   time.Duration
	useHourly  bool
}

func parseRange(raw string) (rangeSpec, *common.ServiceError) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "1h":
		return rangeSpec{name: "1h", resolution: "1m", duration: 1 * time.Hour, useHourly: false}, nil
	case "24h":
		return rangeSpec{name: "24h", resolution: "1m", duration: 24 * time.Hour, useHourly: false}, nil
	case "7d":
		return rangeSpec{name: "7d", resolution: "1h", duration: 7 * 24 * time.Hour, useHourly: true}, nil
	case "30d":
		return rangeSpec{name: "30d", resolution: "1h", duration: 30 * 24 * time.Hour, useHourly: true}, nil
	default:
		return rangeSpec{}, common.Err("range must be one of 1h, 24h, 7d, 30d", "VALIDATION_ERROR")
	}
}

type aeroSelfStatusTelemetry struct {
	CurrentPlayers *int32   `json:"currentPlayers,omitempty"`
	Tps            *float64 `json:"tps,omitempty"`
	Mspt           *float64 `json:"mspt,omitempty"`
}

type serverSampleJSON struct {
	ServerID    string   `json:"server_id"`
	CPUPercent  float64  `json:"cpu_percent"`
	MemoryBytes int64    `json:"memory_bytes"`
	Players     int32    `json:"players"`
	TPS         *float64 `json:"tps"`
	MSPT        *float64 `json:"mspt"`
}

type nodeSampleJSON struct {
	NodeID        string  `json:"node_id"`
	CPUPercent    float64 `json:"cpu_percent"`
	MemoryUsedMB  int32   `json:"memory_used_mb"`
	MemoryTotalMB int32   `json:"memory_total_mb"`
	DiskUsedMB    int64   `json:"disk_used_mb"`
	DiskTotalMB   int64   `json:"disk_total_mb"`
	ServerCount   int32   `json:"server_count"`
	PlayerCount   int32   `json:"player_count"`
}

// AeroMGetter is a narrow interface satisfied by *redis.Client (via adapter)
// or an in-memory stub in tests.
type AeroMGetter interface {
	MGetStrings(ctx context.Context, keys []string) ([]any, error)
}

type redisMGetter struct{ rdb *redis.Client }

func (r redisMGetter) MGetStrings(ctx context.Context, keys []string) ([]any, error) {
	return r.rdb.MGet(ctx, keys...).Result()
}

// Service collects, persists, rolls up, prunes, queries, and renders fleet metrics.
type Service struct {
	q      *db.Queries
	stats  *servers.StatsCache
	nodes  *nodes.Manager
	aero   AeroMGetter
	leader *ha.Manager
	now    func() time.Time
	log    *slog.Logger
}

// SetLeader attaches an optional HA distributed leader manager.
func (s *Service) SetLeader(leader *ha.Manager) {
	if s != nil {
		s.leader = leader
	}
}

// NewService constructs a metrics Service.
func NewService(q *db.Queries, stats *servers.StatsCache, nodeMgr *nodes.Manager, rdb *redis.Client) *Service {
	var aero AeroMGetter
	if rdb != nil {
		aero = redisMGetter{rdb: rdb}
	}
	return &Service{
		q:     q,
		stats: stats,
		nodes: nodeMgr,
		aero:  aero,
		now:   time.Now,
		log:   applog.With("metrics"),
	}
}

// SetAeroReader overrides the Aero Redis MGet source (used in unit tests).
func (s *Service) SetAeroReader(reader AeroMGetter) {
	if s != nil {
		s.aero = reader
	}
}

// SetNow overrides the clock (used in unit tests).
func (s *Service) SetNow(fn func() time.Time) {
	if s != nil && fn != nil {
		s.now = fn
	}
}

// StartLoop launches the 60s metrics collector and hourly retention pruner.
func (s *Service) StartLoop(ctx context.Context) {
	if s == nil {
		return
	}
	loops.Start(ctx, CollectInterval, func(loopCtx context.Context) {
		leaseCtx, releaseLease, ok := s.leader.AcquireOrHoldContext(loopCtx, ha.LockMetricsCollector, ha.TTLMetricsCollector)
		if !ok {
			return
		}
		defer releaseLease()
		tickCtx, cancel := context.WithTimeout(leaseCtx, collectTimeout)
		defer cancel()
		if err := s.CollectOnce(tickCtx); err != nil {
			s.log.Warn("Metrics collection tick failed", "error", err)
		}
	})
	loops.Start(ctx, PruneInterval, func(loopCtx context.Context) {
		leaseCtx, releaseLease, ok := s.leader.AcquireOrHoldContext(loopCtx, ha.LockMetricsCollector, ha.TTLMetricsCollector)
		if !ok {
			return
		}
		defer releaseLease()
		tickCtx, cancel := context.WithTimeout(leaseCtx, pruneTimeout)
		defer cancel()
		if err := s.PruneOldMetrics(tickCtx); err != nil {
			s.log.Warn("Metrics retention pruning failed", "error", err)
		}
	})
	s.log.Info("Metrics persistence loop started", "collectInterval", CollectInterval.String(), "pruneInterval", PruneInterval.String())
}

// CollectOnce flushes current StatsCache, Aero Redis TPS/MSPT telemetry, and
// node heartbeat resource snapshots into 1m sample tables and refreshes hourly rollups.
func (s *Service) CollectOnce(ctx context.Context) error {
	if s == nil || s.q == nil {
		return nil
	}
	now := s.now().UTC()
	sampledAt := now.Truncate(time.Minute)

	serverSamples, serverPlayersByID := s.buildServerSamples(ctx)
	if len(serverSamples) > 0 {
		raw, err := json.Marshal(serverSamples)
		if err != nil {
			return fmt.Errorf("marshal server samples: %w", err)
		}
		if err := s.q.BatchUpsertServerMetricsSamples(ctx, db.BatchUpsertServerMetricsSamplesParams{
			SampledAt:   sampledAt,
			SamplesJson: raw,
		}); err != nil {
			return fmt.Errorf("batch upsert server metrics: %w", err)
		}
		rollupSince := sampledAt.Add(-time.Hour).Truncate(time.Hour)
		if err := s.q.RollupServerMetricsHourly(ctx, rollupSince); err != nil {
			s.log.Warn("Server hourly metrics rollup failed", "error", err)
		}
	}

	nodeSamples := s.buildNodeSamples(ctx, serverPlayersByID)
	if len(nodeSamples) > 0 {
		raw, err := json.Marshal(nodeSamples)
		if err != nil {
			return fmt.Errorf("marshal node samples: %w", err)
		}
		if err := s.q.BatchUpsertNodeMetricsSamples(ctx, db.BatchUpsertNodeMetricsSamplesParams{
			SampledAt:   sampledAt,
			SamplesJson: raw,
		}); err != nil {
			return fmt.Errorf("batch upsert node metrics: %w", err)
		}
		rollupSince := sampledAt.Add(-time.Hour).Truncate(time.Hour)
		if err := s.q.RollupNodeMetricsHourly(ctx, rollupSince); err != nil {
			s.log.Warn("Node hourly metrics rollup failed", "error", err)
		}
	}

	return nil
}

// PruneOldMetrics removes raw 1m samples older than 24h and hourly rollups older than 30d.
func (s *Service) PruneOldMetrics(ctx context.Context) error {
	if s == nil || s.q == nil {
		return nil
	}
	now := s.now().UTC()
	rawCutoff := now.Add(-RawRetention)
	hourlyCutoff := now.Add(-HourlyRetention)

	var firstErr error
	if _, err := s.q.PruneServerMetricsSamplesBefore(ctx, rawCutoff); err != nil && firstErr == nil {
		firstErr = fmt.Errorf("prune server raw metrics: %w", err)
	}
	if _, err := s.q.PruneNodeMetricsSamplesBefore(ctx, rawCutoff); err != nil && firstErr == nil {
		firstErr = fmt.Errorf("prune node raw metrics: %w", err)
	}
	if _, err := s.q.PruneServerMetricsHourlyBefore(ctx, hourlyCutoff); err != nil && firstErr == nil {
		firstErr = fmt.Errorf("prune server hourly metrics: %w", err)
	}
	if _, err := s.q.PruneNodeMetricsHourlyBefore(ctx, hourlyCutoff); err != nil && firstErr == nil {
		firstErr = fmt.Errorf("prune node hourly metrics: %w", err)
	}
	return firstErr
}

// GetServerMetrics returns historical metrics for serverID over rangeParam.
func (s *Service) GetServerMetrics(ctx context.Context, serverID, rangeParam string) (ServerMetricsResponse, *common.ServiceError) {
	spec, svcErr := parseRange(rangeParam)
	if svcErr != nil {
		return ServerMetricsResponse{}, svcErr
	}
	if _, err := s.q.GetServerByID(ctx, serverID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ServerMetricsResponse{}, common.Err("Server not found", "NOT_FOUND")
		}
		return ServerMetricsResponse{}, common.Err("Failed to load server", "FETCH_ERROR")
	}

	since := s.now().UTC().Add(-spec.duration)
	points := make([]ServerMetricPoint, 0)

	if spec.useHourly {
		rows, err := s.q.ListServerMetricsHourly(ctx, db.ListServerMetricsHourlyParams{
			ServerID:   serverID,
			BucketHour: since.Truncate(time.Hour),
		})
		if err != nil {
			return ServerMetricsResponse{}, common.Err("Failed to query server metrics", "FETCH_ERROR")
		}
		for _, r := range rows {
			points = append(points, ServerMetricPoint{
				Timestamp:   r.BucketHour.UTC().Format(time.RFC3339),
				CPUPercent:  r.CpuAvg,
				MemoryBytes: r.MemoryAvgBytes,
				Players:     r.PlayersMax,
				TPS:         r.TpsAvg,
				MSPT:        r.MsptAvg,
			})
		}
	} else {
		rows, err := s.q.ListServerMetricsSamples(ctx, db.ListServerMetricsSamplesParams{
			ServerID:  serverID,
			SampledAt: since,
		})
		if err != nil {
			return ServerMetricsResponse{}, common.Err("Failed to query server metrics", "FETCH_ERROR")
		}
		for _, r := range rows {
			points = append(points, ServerMetricPoint{
				Timestamp:   r.SampledAt.UTC().Format(time.RFC3339),
				CPUPercent:  r.CpuPercent,
				MemoryBytes: r.MemoryBytes,
				Players:     r.Players,
				TPS:         r.Tps,
				MSPT:        r.Mspt,
			})
		}
	}

	return ServerMetricsResponse{
		Range:      spec.name,
		Resolution: spec.resolution,
		Points:     points,
	}, nil
}

// GetNodeMetrics returns historical metrics for nodeID over rangeParam.
func (s *Service) GetNodeMetrics(ctx context.Context, nodeID, rangeParam string) (NodeMetricsResponse, *common.ServiceError) {
	spec, svcErr := parseRange(rangeParam)
	if svcErr != nil {
		return NodeMetricsResponse{}, svcErr
	}
	if _, err := s.q.GetNodeByID(ctx, nodeID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return NodeMetricsResponse{}, common.Err("Node not found", "NOT_FOUND")
		}
		return NodeMetricsResponse{}, common.Err("Failed to load node", "FETCH_ERROR")
	}

	since := s.now().UTC().Add(-spec.duration)
	points := make([]NodeMetricPoint, 0)

	if spec.useHourly {
		rows, err := s.q.ListNodeMetricsHourly(ctx, db.ListNodeMetricsHourlyParams{
			NodeID:     nodeID,
			BucketHour: since.Truncate(time.Hour),
		})
		if err != nil {
			return NodeMetricsResponse{}, common.Err("Failed to query node metrics", "FETCH_ERROR")
		}
		for _, r := range rows {
			points = append(points, NodeMetricPoint{
				Timestamp:     r.BucketHour.UTC().Format(time.RFC3339),
				CPUPercent:    r.CpuAvg,
				MemoryUsedMB:  r.MemoryUsedAvgMb,
				MemoryTotalMB: r.MemoryTotalMb,
				DiskUsedMB:    r.DiskUsedAvgMb,
				DiskTotalMB:   r.DiskTotalMb,
				ServerCount:   r.ServerCountMax,
				PlayerCount:   r.PlayerCountMax,
			})
		}
	} else {
		rows, err := s.q.ListNodeMetricsSamples(ctx, db.ListNodeMetricsSamplesParams{
			NodeID:    nodeID,
			SampledAt: since,
		})
		if err != nil {
			return NodeMetricsResponse{}, common.Err("Failed to query node metrics", "FETCH_ERROR")
		}
		for _, r := range rows {
			points = append(points, NodeMetricPoint{
				Timestamp:     r.SampledAt.UTC().Format(time.RFC3339),
				CPUPercent:    r.CpuPercent,
				MemoryUsedMB:  r.MemoryUsedMb,
				MemoryTotalMB: r.MemoryTotalMb,
				DiskUsedMB:    r.DiskUsedMb,
				DiskTotalMB:   r.DiskTotalMb,
				ServerCount:   r.ServerCount,
				PlayerCount:   r.PlayerCount,
			})
		}
	}

	return NodeMetricsResponse{
		Range:      spec.name,
		Resolution: spec.resolution,
		Points:     points,
	}, nil
}

func nullableNonNegativeFloat(v float64) *float64 {
	if v < 0 {
		return nil
	}
	out := v
	return &out
}

// GetFleetMetrics returns fleet-wide aggregated historical metrics over rangeParam.
func (s *Service) GetFleetMetrics(ctx context.Context, rangeParam string) (FleetMetricsResponse, *common.ServiceError) {
	spec, svcErr := parseRange(rangeParam)
	if svcErr != nil {
		return FleetMetricsResponse{}, svcErr
	}

	since := s.now().UTC().Add(-spec.duration)
	points := make([]FleetMetricPoint, 0)

	if spec.useHourly {
		rows, err := s.q.ListFleetMetricsHourly(ctx, since.Truncate(time.Hour))
		if err != nil {
			return FleetMetricsResponse{}, common.Err("Failed to query fleet metrics", "FETCH_ERROR")
		}
		for _, r := range rows {
			points = append(points, FleetMetricPoint{
				Timestamp:                r.BucketTs.UTC().Format(time.RFC3339),
				TotalPlayers:             r.TotalPlayers,
				RunningServers:           r.RunningServers,
				TotalCPUPercent:          r.TotalCpuPercent,
				AvgCPUPercent:            r.AvgCpuPercent,
				TotalMemoryBytes:         r.TotalMemoryBytes,
				TotalMemoryCapacityBytes: r.TotalMemoryCapacityBytes,
				AvgTPS:                   nullableNonNegativeFloat(r.AvgTps),
				AvgMSPT:                  nullableNonNegativeFloat(r.AvgMspt),
			})
		}
	} else {
		rows, err := s.q.ListFleetMetricsSamples(ctx, since)
		if err != nil {
			return FleetMetricsResponse{}, common.Err("Failed to query fleet metrics", "FETCH_ERROR")
		}
		for _, r := range rows {
			points = append(points, FleetMetricPoint{
				Timestamp:                r.BucketTs.UTC().Format(time.RFC3339),
				TotalPlayers:             r.TotalPlayers,
				RunningServers:           r.RunningServers,
				TotalCPUPercent:          r.TotalCpuPercent,
				AvgCPUPercent:            r.AvgCpuPercent,
				TotalMemoryBytes:         r.TotalMemoryBytes,
				TotalMemoryCapacityBytes: r.TotalMemoryCapacityBytes,
				AvgTPS:                   nullableNonNegativeFloat(r.AvgTps),
				AvgMSPT:                  nullableNonNegativeFloat(r.AvgMspt),
			})
		}
	}

	return FleetMetricsResponse{
		Range:      spec.name,
		Resolution: spec.resolution,
		Points:     points,
	}, nil
}

func (s *Service) buildServerSamples(ctx context.Context) ([]serverSampleJSON, map[string]int32) {
	playersByID := make(map[string]int32)
	if s.stats == nil {
		return nil, playersByID
	}
	cached := s.stats.List(nil)
	if len(cached) == 0 {
		return nil, playersByID
	}

	ids := make([]string, 0, len(cached))
	for _, st := range cached {
		if st != nil && st.GetServerId() != "" {
			ids = append(ids, st.GetServerId())
		}
	}
	aeroMap := s.loadAeroTelemetry(ctx, ids)

	samples := make([]serverSampleJSON, 0, len(cached))
	for _, st := range cached {
		if st == nil || st.GetServerId() == "" {
			continue
		}
		id := st.GetServerId()
		players := st.GetPlayers()
		var tps *float64
		if st.Tps != nil {
			v := *st.Tps
			tps = &v
		}
		var mspt *float64
		if aero, ok := aeroMap[id]; ok {
			if aero.Tps != nil {
				v := *aero.Tps
				tps = &v
			}
			if aero.Mspt != nil {
				v := *aero.Mspt
				mspt = &v
			}
			if players == 0 && aero.CurrentPlayers != nil && *aero.CurrentPlayers > 0 {
				players = *aero.CurrentPlayers
			}
		}
		if tps == nil {
			tps = deriveTPSFromMSPT(mspt)
		}
		memBytes := int64(st.GetMemory()) * 1024 * 1024
		if memBytes < 0 {
			memBytes = 0
		}
		playersByID[id] = players
		samples = append(samples, serverSampleJSON{
			ServerID:    id,
			CPUPercent:  st.GetCpu(),
			MemoryBytes: memBytes,
			Players:     players,
			TPS:         tps,
			MSPT:        mspt,
		})
	}
	return samples, playersByID
}

func (s *Service) buildNodeSamples(ctx context.Context, serverPlayersByID map[string]int32) []nodeSampleJSON {
	if s.nodes == nil {
		return nil
	}
	conns := s.nodes.Connections()
	if len(conns) == 0 {
		return nil
	}

	// Best-effort player totals per node from DB servers + live stats map.
	playersByNode := make(map[string]int32)
	if srvRows, err := s.q.ListServers(ctx, db.ListServersParams{}); err == nil {
		for _, srv := range srvRows {
			if p, ok := serverPlayersByID[srv.ID]; ok {
				playersByNode[srv.NodeID] += p
			} else if srv.CurrentPlayers > 0 {
				playersByNode[srv.NodeID] += srv.CurrentPlayers
			}
		}
	}

	samples := make([]nodeSampleJSON, 0, len(conns))
	for nodeID, conn := range conns {
		if conn == nil || conn.LastHeartbeatData == nil {
			continue
		}
		hb := conn.LastHeartbeatData
		playerCount := playersByNode[nodeID]
		if playerCount == 0 {
			for _, srvID := range hb.RunningServers {
				playerCount += serverPlayersByID[srvID]
			}
		}
		cpuPercent, memUsedMB, memTotalMB, diskUsedMB, diskTotalMB := resolveNodeMetrics(conn, s.stats)
		samples = append(samples, nodeSampleJSON{
			NodeID:        nodeID,
			CPUPercent:    cpuPercent,
			MemoryUsedMB:  memUsedMB,
			MemoryTotalMB: memTotalMB,
			DiskUsedMB:    diskUsedMB,
			DiskTotalMB:   diskTotalMB,
			ServerCount:   int32(len(hb.RunningServers)),
			PlayerCount:   playerCount,
		})
	}
	return samples
}

// deriveTPSFromMSPT derives Minecraft TPS (capped at 20.0, rounded to 2 decimals)
// when positive MSPT telemetry is reported without an explicit TPS value.
func deriveTPSFromMSPT(mspt *float64) *float64 {
	if mspt == nil || *mspt <= 0 || math.IsNaN(*mspt) || math.IsInf(*mspt, 0) {
		return nil
	}
	raw := math.Min(20.0, 1000.0/(*mspt))
	rounded := math.Round(raw*100) / 100
	return &rounded
}

func clampPercent(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return math.Round(v*100) / 100
}

func resolveNodeMetrics(conn *nodes.Connection, stats *servers.StatsCache) (cpuPercent float64, memUsedMB, memTotalMB int32, diskUsedMB, diskTotalMB int64) {
	hb := conn.LastHeartbeatData
	hw := conn.LastHardwareSnapshot

	cpuPercent = clampPercent(hb.Allocated.Cpu)
	if cpuPercent == 0 && stats != nil && len(hb.RunningServers) > 0 {
		var sumCPU float64
		for _, srvID := range hb.RunningServers {
			if st := stats.Get(srvID); st != nil && st.GetCpu() > 0 {
				sumCPU += st.GetCpu()
			}
		}
		if sumCPU > 0 {
			cores := hb.Total.Cpu
			if hw != nil && hw.GetCpu() != nil && hw.GetCpu().GetCores() > 0 {
				cores = float64(hw.GetCpu().GetCores())
			}
			if cores <= 0 {
				cores = 1
			}
			cpuPercent = clampPercent(sumCPU / cores)
		}
	}

	memUsedMB = hb.Allocated.Memory
	memTotalMB = hb.Total.Memory
	if hw != nil && hw.GetMemory() != nil && hw.GetMemory().GetTotal() > 0 {
		total := hw.GetMemory().GetTotal()
		avail := hw.GetMemory().GetAvailable()
		if avail < 0 {
			avail = 0
		}
		if avail > total {
			avail = total
		}
		memTotalMB = total
		memUsedMB = total - avail
	}
	if memUsedMB < 0 {
		memUsedMB = 0
	}

	diskUsedMB = int64(hb.Allocated.Disk)
	diskTotalMB = int64(hb.Total.Disk)
	if hw != nil && hw.GetStorage() != nil && hw.GetStorage().GetTotal() > 0 {
		total := int64(hw.GetStorage().GetTotal())
		avail := int64(hw.GetStorage().GetAvailable())
		if avail < 0 {
			avail = 0
		}
		if avail > total {
			avail = total
		}
		diskTotalMB = total
		diskUsedMB = total - avail
	}
	if diskUsedMB < 0 {
		diskUsedMB = 0
	}

	return cpuPercent, memUsedMB, memTotalMB, diskUsedMB, diskTotalMB
}

func (s *Service) loadAeroTelemetry(ctx context.Context, serverIDs []string) map[string]aeroSelfStatusTelemetry {
	out := make(map[string]aeroSelfStatusTelemetry)
	if s.aero == nil || len(serverIDs) == 0 {
		return out
	}
	keys := make([]string, len(serverIDs))
	for i, id := range serverIDs {
		keys[i] = "aero:selfstatus:" + id
	}
	vals, err := s.aero.MGetStrings(ctx, keys)
	if err != nil {
		return out
	}
	for i, raw := range vals {
		if raw == nil || i >= len(serverIDs) {
			continue
		}
		var b []byte
		switch v := raw.(type) {
		case string:
			b = []byte(v)
		case []byte:
			b = v
		default:
			continue
		}
		var entry aeroSelfStatusTelemetry
		if json.Unmarshal(b, &entry) == nil {
			out[serverIDs[i]] = entry
		}
	}
	return out
}
