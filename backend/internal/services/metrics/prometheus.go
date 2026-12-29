package metrics

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

type groupScalingSnapshot struct {
	Enabled         bool `json:"enabled"`
	MinInstances    int  `json:"minInstances"`
	HealCircuitOpen bool `json:"healCircuitOpen"`
}

// RenderPrometheus builds the Prometheus text exposition (version 0.0.4)
// payload covering nodes, servers, groups, jobs, and open crash-loop circuits.
func (s *Service) RenderPrometheus(ctx context.Context) (string, error) {
	var b strings.Builder

	nodeRows, err := s.q.ListNodes(ctx)
	if err != nil {
		return "", fmt.Errorf("list nodes: %w", err)
	}
	sort.Slice(nodeRows, func(i, j int) bool { return nodeRows[i].ID < nodeRows[j].ID })

	resRows, err := s.q.ListNodeResources(ctx)
	if err != nil {
		return "", fmt.Errorf("list node resources: %w", err)
	}
	resByNode := make(map[string]db.NodeResource, len(resRows))
	for _, r := range resRows {
		resByNode[r.NodeID] = r
	}

	serverRows, err := s.q.ListServers(ctx, db.ListServersParams{})
	if err != nil {
		return "", fmt.Errorf("list servers: %w", err)
	}
	sort.Slice(serverRows, func(i, j int) bool { return serverRows[i].ID < serverRows[j].ID })

	groupRows, err := s.q.ListServerGroups(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("list groups: %w", err)
	}
	sort.Slice(groupRows, func(i, j int) bool { return groupRows[i].ID < groupRows[j].ID })

	jobCounts, err := s.q.JobStatusCounts(ctx)
	if err != nil {
		return "", fmt.Errorf("job status counts: %w", err)
	}

	connectedCount := 0
	if s.nodes != nil {
		connectedCount = len(s.nodes.ConnectedNodeIDs())
	}

	// 1. aelion_nodes_connected
	writeHeader(&b, "aelion_nodes_connected", "Number of daemon nodes connected to any panel replica.", "gauge")
	fmt.Fprintf(&b, "aelion_nodes_connected %d\n", connectedCount)

	// 2. aelion_node_memory_bytes
	writeHeader(&b, "aelion_node_memory_bytes", "Node memory usage and capacity in bytes.", "gauge")
	for _, n := range nodeRows {
		var usedMB, totalMB int64
		if res, ok := resByNode[n.ID]; ok {
			usedMB = int64(res.AllocatedMemoryMb)
			totalMB = int64(res.TotalMemoryMb)
		}
		if s.nodes != nil {
			if conn := s.nodes.GetConnection(n.ID); conn != nil && conn.LastHardwareSnapshot != nil &&
				conn.LastHardwareSnapshot.GetMemory() != nil && conn.LastHardwareSnapshot.GetMemory().GetTotal() > 0 {
				total := int64(conn.LastHardwareSnapshot.GetMemory().GetTotal())
				avail := int64(conn.LastHardwareSnapshot.GetMemory().GetAvailable())
				if avail < 0 {
					avail = 0
				}
				if avail > total {
					avail = total
				}
				usedMB = total - avail
				totalMB = total
			} else if hb := s.nodes.LastHeartbeat(n.ID); hb != nil {
				if hb.Allocated.Memory > 0 {
					usedMB = int64(hb.Allocated.Memory)
				}
				if hb.Total.Memory > 0 {
					totalMB = int64(hb.Total.Memory)
				}
			}
		}
		writeMetric(&b, "aelion_node_memory_bytes", [][2]string{
			{"node_id", n.ID},
			{"node_name", n.Name},
			{"kind", "used"},
		}, float64(usedMB*1024*1024))
		writeMetric(&b, "aelion_node_memory_bytes", [][2]string{
			{"node_id", n.ID},
			{"node_name", n.Name},
			{"kind", "total"},
		}, float64(totalMB*1024*1024))
	}

	// Load Aero Redis telemetry for all servers in one MGet.
	srvIDs := make([]string, len(serverRows))
	for i, srv := range serverRows {
		srvIDs[i] = srv.ID
	}
	aeroMap := s.loadAeroTelemetry(ctx, srvIDs)

	type srvSnap struct {
		srv      db.Server
		up       int
		players  int32
		cpu      float64
		memBytes int64
		tps      *float64
		mspt     *float64
	}
	snaps := make([]srvSnap, 0, len(serverRows))
	serversByGroup := make(map[string][]db.Server)
	healthyByGroup := make(map[string]int)
	openCircuits := 0

	for _, srv := range serverRows {
		var live types.ServerStatus
		if s.nodes != nil {
			live = servers.ComputeLiveStatus(srv, s.nodes)
		} else {
			live = mappers.ServerStatusFromDb(string(srv.Status))
		}
		up := 0
		if live == types.ServerStatus_SERVER_STATUS_RUNNING {
			up = 1
		}
		if srv.Status == db.ServerStatusCRASHED && srv.LastError != nil && strings.Contains(strings.ToLower(*srv.LastError), "crash_loop") {
			openCircuits++
		}
		if srv.GroupID != nil && *srv.GroupID != "" {
			gid := *srv.GroupID
			serversByGroup[gid] = append(serversByGroup[gid], srv)
			if live == types.ServerStatus_SERVER_STATUS_RUNNING || live == types.ServerStatus_SERVER_STATUS_STARTING {
				healthyByGroup[gid]++
			}
		}

		players := srv.CurrentPlayers
		var cpu float64
		var memBytes int64
		var tps, mspt *float64
		if s.stats != nil {
			if st := s.stats.Get(srv.ID); st != nil {
				cpu = st.GetCpu()
				if st.GetMemory() > 0 {
					memBytes = int64(st.GetMemory()) * 1024 * 1024
				}
				if st.GetPlayers() > 0 || players == 0 {
					players = st.GetPlayers()
				}
				if st.Tps != nil {
					v := *st.Tps
					tps = &v
				}
			}
		}
		if aero, ok := aeroMap[srv.ID]; ok {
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
		snaps = append(snaps, srvSnap{
			srv:      srv,
			up:       up,
			players:  players,
			cpu:      cpu,
			memBytes: memBytes,
			tps:      tps,
			mspt:     mspt,
		})
	}

	// 3. aelion_server_up
	writeHeader(&b, "aelion_server_up", "Whether a managed Minecraft server is currently running (1) or not (0).", "gauge")
	for _, sn := range snaps {
		writeMetric(&b, "aelion_server_up", serverLabels(sn.srv), float64(sn.up))
	}

	// 4. aelion_server_players
	writeHeader(&b, "aelion_server_players", "Current online player count per server.", "gauge")
	for _, sn := range snaps {
		writeMetric(&b, "aelion_server_players", serverLabels(sn.srv), float64(sn.players))
	}

	// 5. aelion_server_cpu_percent
	writeHeader(&b, "aelion_server_cpu_percent", "Current CPU usage percentage per server.", "gauge")
	for _, sn := range snaps {
		writeMetric(&b, "aelion_server_cpu_percent", serverLabels(sn.srv), sn.cpu)
	}

	// 6. aelion_server_memory_bytes
	writeHeader(&b, "aelion_server_memory_bytes", "Current memory usage in bytes per server.", "gauge")
	for _, sn := range snaps {
		writeMetric(&b, "aelion_server_memory_bytes", serverLabels(sn.srv), float64(sn.memBytes))
	}

	// 7. aelion_server_tps
	writeHeader(&b, "aelion_server_tps", "Server ticks per second reported by Aero telemetry.", "gauge")
	for _, sn := range snaps {
		if sn.tps != nil {
			writeMetric(&b, "aelion_server_tps", serverLabels(sn.srv), *sn.tps)
		}
	}

	// 8. aelion_server_mspt
	writeHeader(&b, "aelion_server_mspt", "Server milliseconds per tick reported by Aero telemetry.", "gauge")
	for _, sn := range snaps {
		if sn.mspt != nil {
			writeMetric(&b, "aelion_server_mspt", serverLabels(sn.srv), *sn.mspt)
		}
	}

	// 9. aelion_group_instances
	writeHeader(&b, "aelion_group_instances", "Server group instance counts by state (desired, healthy, stale).", "gauge")
	for _, g := range groupRows {
		var sc groupScalingSnapshot
		if len(g.Scaling) > 0 {
			_ = json.Unmarshal(g.Scaling, &sc)
		}
		if sc.HealCircuitOpen {
			openCircuits++
		}
		desired := sc.MinInstances
		if desired < 0 {
			desired = 0
		}
		healthy := healthyByGroup[g.ID]
		stale := 0
		deploy := groups.ParseTemplateDeploy(g.TemplateDeploy)
		target := groups.GroupTemplateRolloutTarget{TemplateID: g.TemplateID}
		if g.TemplateRevision != nil {
			target.Revision = int(*g.TemplateRevision)
		}
		if deploy.Rollout != nil && deploy.Rollout.TargetTemplateID != "" {
			target.TemplateID = deploy.Rollout.TargetTemplateID
			target.Revision = deploy.Rollout.TargetRevision
		}
		for _, srv := range serversByGroup[g.ID] {
			if srv.ManagementType != db.ServerManagementTypeGROUP {
				continue
			}
			if groups.IsServerStale(groups.GroupServerRolloutRecord{
				TemplateID:       srv.TemplateID,
				TemplateRevision: srv.TemplateRevision,
			}, target) {
				stale++
			}
		}

		writeMetric(&b, "aelion_group_instances", [][2]string{{"group_id", g.ID}, {"group_name", g.Name}, {"state", "desired"}}, float64(desired))
		writeMetric(&b, "aelion_group_instances", [][2]string{{"group_id", g.ID}, {"group_name", g.Name}, {"state", "healthy"}}, float64(healthy))
		writeMetric(&b, "aelion_group_instances", [][2]string{{"group_id", g.ID}, {"group_name", g.Name}, {"state", "stale"}}, float64(stale))
	}

	// 10. aelion_jobs_total
	writeHeader(&b, "aelion_jobs_total", "Total tracked background jobs grouped by status.", "gauge")
	statusTotals := map[string]int32{
		"pending":    0,
		"processing": 0,
		"completed":  0,
		"failed":     0,
		"cancelled":  0,
	}
	for _, jc := range jobCounts {
		statusTotals[strings.ToLower(string(jc.Status))] = jc.Count
	}
	orderedStatuses := []string{"pending", "processing", "completed", "failed", "cancelled"}
	for _, st := range orderedStatuses {
		writeMetric(&b, "aelion_jobs_total", [][2]string{{"status", st}}, float64(statusTotals[st]))
	}

	// 11. aelion_crash_loop_circuits_open
	writeHeader(&b, "aelion_crash_loop_circuits_open", "Number of currently open server crash-loop or group heal circuit breakers.", "gauge")
	fmt.Fprintf(&b, "aelion_crash_loop_circuits_open %d\n", openCircuits)

	return b.String(), nil
}

func serverLabels(srv db.Server) [][2]string {
	return [][2]string{
		{"server_id", srv.ID},
		{"server_name", srv.Name},
		{"node_id", srv.NodeID},
	}
}

func writeHeader(b *strings.Builder, name, help, metricType string) {
	fmt.Fprintf(b, "# HELP %s %s\n", name, help)
	fmt.Fprintf(b, "# TYPE %s %s\n", name, metricType)
}

func writeMetric(b *strings.Builder, name string, labels [][2]string, value float64) {
	b.WriteString(name)
	if len(labels) > 0 {
		b.WriteByte('{')
		for i, kv := range labels {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(kv[0])
			b.WriteString(`="`)
			b.WriteString(escapePromLabel(kv[1]))
			b.WriteByte('"')
		}
		b.WriteByte('}')
	}
	b.WriteByte(' ')
	b.WriteString(strconv.FormatFloat(value, 'f', -1, 64))
	b.WriteByte('\n')
}

func escapePromLabel(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			continue
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
