package health

import (
	"context"
	"net"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

var startTime = time.Now()

// StartTime returns process start time for liveness probes.
func StartTime() time.Time { return startTime }

// Checker aggregates system health probes.
type Checker struct {
	pool  *pgxpool.Pool
	q     *db.Queries
	redis *redis.Client
	nodes *nodes.Manager
}

func New(pool *pgxpool.Pool, q *db.Queries, rdb *redis.Client, nodeManager *nodes.Manager) *Checker {
	return &Checker{pool: pool, q: q, redis: rdb, nodes: nodeManager}
}

// StatusIssue mirrors shared StatusIssue.
type StatusIssue struct {
	Severity string `json:"severity"`
	Message  string `json:"message"`
	Detail   string `json:"detail,omitempty"`
}

// DetailedHealth mirrors TS HealthData.
type DetailedHealth struct {
	Status            string           `json:"status"`
	StatusIssues      []StatusIssue    `json:"statusIssues"`
	Uptime            int64            `json:"uptime"`
	Version           string           `json:"version"`
	NodeVersion       string           `json:"nodeVersion"`
	MemoryUsage       map[string]any   `json:"memoryUsage"`
	ServerInfo        map[string]any   `json:"serverInfo"`
	NetworkInterfaces []map[string]any `json:"networkInterfaces"`
	Database          map[string]any   `json:"database"`
	ConnectedNodes    int              `json:"connectedNodes"`
	TotalNodes        int              `json:"totalNodes"`
	ActiveServers     int              `json:"activeServers"`
	TotalServers      int              `json:"totalServers"`
}

var (
	cacheMu  sync.Mutex
	cached   *DetailedHealth
	cachedAt time.Time
)

// Detailed returns the full health payload (cached 60s).
func (c *Checker) Detailed(ctx context.Context) DetailedHealth {
	cacheMu.Lock()
	if cached != nil && time.Since(cachedAt) < 60*time.Second {
		out := *cached
		cacheMu.Unlock()
		return out
	}
	cacheMu.Unlock()

	dbStart := time.Now()
	dbOK := c.pool.Ping(ctx) == nil
	dbMs := time.Since(dbStart).Milliseconds()

	totalNodes64, _ := c.q.CountNodes(ctx)
	totalServers64, _ := c.q.CountServers(ctx)
	activeServers64, _ := c.q.CountRunningServers(ctx)
	totalNodes := int(totalNodes64)
	totalServers := int(totalServers64)
	activeServers := int(activeServers64)
	connected := len(c.nodes.Connections())

	issues := []StatusIssue{}
	status := "healthy"
	if !dbOK {
		status = "unhealthy"
		issues = append(issues, StatusIssue{Severity: "critical", Message: "Database connection failed"})
	} else if dbMs > 1000 {
		status = "degraded"
		issues = append(issues, StatusIssue{Severity: "warning", Message: "Database response slow"})
	}
	if connected == 0 && totalNodes > 0 {
		if status != "unhealthy" {
			status = "degraded"
		}
		issues = append(issues, StatusIssue{Severity: "warning", Message: "No nodes connected"})
	}

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	out := DetailedHealth{
		Status: status, StatusIssues: issues,
		Uptime: int64(time.Since(startTime).Seconds()), Version: aero.PanelVersion, NodeVersion: runtime.Version(),
		MemoryUsage:       buildMemoryUsage(mem.HeapAlloc, mem.HeapSys, probeSystemMemory()),
		ServerInfo:        serverInfo(),
		NetworkInterfaces: listNetworkInterfaces(),
		Database:          map[string]any{"connected": dbOK, "responseTime": dbMs},
		ConnectedNodes:    connected, TotalNodes: totalNodes, ActiveServers: activeServers, TotalServers: totalServers,
	}
	cacheMu.Lock()
	cp := out
	cached = &cp
	cachedAt = time.Now()
	cacheMu.Unlock()
	return out
}

// Ready checks dependency readiness.
func (c *Checker) Ready(ctx context.Context) (bool, map[string]map[string]any) {
	checks := map[string]map[string]any{
		"database":          {"ok": c.pool.Ping(ctx) == nil},
		"redis":             {"ok": true},
		"daemonConnections": {"ok": true},
	}
	if c.redis != nil {
		if err := c.redis.Ping(ctx).Err(); err != nil {
			checks["redis"] = map[string]any{"ok": false, "detail": "Redis unavailable"}
		} else {
			checks["redis"] = map[string]any{"ok": true}
		}
	}
	total64, _ := c.q.CountNodes(ctx)
	total := int(total64)
	connected := len(c.nodes.Connections())
	checks["daemonConnections"] = map[string]any{
		"ok":     total == 0 || connected > 0,
		"detail": "nodes connected",
	}
	if total == 0 {
		checks["daemonConnections"]["detail"] = "No nodes registered yet"
	}
	allReady := true
	for _, ch := range checks {
		if ok, _ := ch["ok"].(bool); !ok {
			allReady = false
			break
		}
	}
	return allReady, checks
}

// ClearCache clears the detailed health cache.
func ClearCache() {
	cacheMu.Lock()
	cached = nil
	cacheMu.Unlock()
}

// NodeHealth returns per-node connectivity diagnostics.
func (c *Checker) NodeHealth(ctx context.Context) (map[string]any, error) {
	rows, err := c.q.ListNodesHealth(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	staleMs := int64(2 * time.Minute / time.Millisecond)
	data := make([]map[string]any, 0, len(rows))
	connected := 0
	stale := 0
	for _, node := range rows {
		live := c.nodes.IsNodeConnected(node.ID)
		if live {
			connected++
		}
		var ageMs *int64
		staleHB := true
		if node.LastHeartbeat != nil {
			age := now.Sub(*node.LastHeartbeat).Milliseconds()
			ageMs = &age
			staleHB = age > staleMs
		}
		if staleHB {
			stale++
		}
		persisted := ""
		if node.Status != nil {
			persisted = string(*node.Status)
		}
		liveStatus := "offline"
		if persisted == "MAINTENANCE" || persisted == "ERROR" {
			liveStatus = persisted
		} else if live {
			liveStatus = "online"
		}
		data = append(data, map[string]any{
			"id": node.ID, "name": node.Name, "status": liveStatus, "persistedStatus": persisted,
			"isDraining": node.IsDraining, "connected": live, "lastHeartbeat": node.LastHeartbeat,
			"heartbeatAgeMs": ageMs, "heartbeatStale": staleHB,
			"registered": node.IsRegistered, "keyRotationDue": node.KeyRotationDue,
			"keyRotationOverdue": node.KeyRotationDue != nil && node.KeyRotationDue.Before(now),
		})
	}
	return map[string]any{
		"total": len(data), "connected": connected, "staleHeartbeats": stale, "nodes": data,
	}, nil
}

func serverInfo() map[string]any {
	hostname, _ := os.Hostname()
	cpus := runtime.NumCPU()
	cpuModel := probeCPUModel()
	if cpuModel == "" {
		cpuModel = runtime.GOARCH
	}
	return map[string]any{
		"hostname": hostname, "platform": runtime.GOOS, "arch": runtime.GOARCH,
		"cpus": cpus, "cpuModel": cpuModel, "osType": runtime.GOOS,
		"osRelease": probeOSRelease(), "nodeEnv": os.Getenv("AELION_ENV"),
	}
}

func buildMemoryUsage(heapAlloc, heapSys uint64, sysMem systemMemory) map[string]any {
	return map[string]any{
		"process": map[string]any{
			"used":       heapAlloc,
			"total":      heapSys,
			"percentage": memPercentage(heapAlloc, heapSys),
		},
		"system": map[string]any{
			"used":       sysMem.Used,
			"total":      sysMem.Total,
			"percentage": sysMem.Percentage,
		},
	}
}

func listNetworkInterfaces() []map[string]any {
	ifaces, err := net.Interfaces()
	if err != nil {
		return []map[string]any{}
	}
	out := make([]map[string]any, 0)
	for _, iface := range ifaces {
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() {
				continue
			}
			addrStr := ip.String()
			if strings.HasPrefix(strings.ToLower(addrStr), "fe80:") {
				continue
			}
			family := "IPv6"
			if ip.To4() != nil {
				family = "IPv4"
			}
			out = append(out, map[string]any{
				"name": iface.Name, "address": addrStr, "family": family,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a["name"] != b["name"] {
			return a["name"].(string) < b["name"].(string)
		}
		return a["address"].(string) < b["address"].(string)
	})
	return out
}

// CacheStats returns the TS-shaped in-memory cache statistics envelope.
func CacheStats() map[string]any {
	empty := func(maxSize int) map[string]any {
		return map[string]any{
			"size": 0, "maxSize": maxSize, "hits": 0, "misses": 0, "sets": 0,
			"deletes": 0, "evictions": 0, "hitRate": 0,
		}
	}
	return map[string]any{
		"settings": empty(100),
		"users":    empty(500),
		"servers":  empty(200),
		"nodes":    empty(50),
		"general":  empty(1000),
	}
}
