package metrics

import (
	"context"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ha"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestGetFleetMetrics_SamplesAndHourly(t *testing.T) {
	now := time.Date(2026, 12, 26, 14, 0, 0, 0, time.UTC)
	mdb := newMockMetricsDB()
	mdb.fleetSamples = []db.ListFleetMetricsSamplesRow{
		{
			BucketTs:                 now.Add(-2 * time.Minute),
			TotalPlayers:             15,
			RunningServers:           4,
			TotalCpuPercent:          84.5,
			AvgCpuPercent:            21.125,
			TotalMemoryBytes:         4 * 1024 * 1024 * 1024,
			TotalMemoryCapacityBytes: 16 * 1024 * 1024 * 1024,
			AvgTps:                   19.8,
			AvgMspt:                  14.5,
		},
		{
			BucketTs:                 now.Add(-1 * time.Minute),
			TotalPlayers:             0,
			RunningServers:           0,
			TotalCpuPercent:          2.0,
			AvgCpuPercent:            2.0,
			TotalMemoryBytes:         512 * 1024 * 1024,
			TotalMemoryCapacityBytes: 16 * 1024 * 1024 * 1024,
			AvgTps:                   -1,
			AvgMspt:                  -1,
		},
	}
	mdb.fleetHourly = []db.ListFleetMetricsHourlyRow{
		{
			BucketTs:                 now.Add(-24 * time.Hour),
			TotalPlayers:             42,
			RunningServers:           8,
			TotalCpuPercent:          160.0,
			AvgCpuPercent:            20.0,
			TotalMemoryBytes:         8 * 1024 * 1024 * 1024,
			TotalMemoryCapacityBytes: 32 * 1024 * 1024 * 1024,
			AvgTps:                   19.95,
			AvgMspt:                  11.2,
		},
	}

	svc := NewService(db.New(mdb), nil, nil, nil)
	svc.SetNow(func() time.Time { return now })
	svc.SetLeader(ha.NewManager(nil))

	res1h, svcErr := svc.GetFleetMetrics(context.Background(), "1h")
	if svcErr != nil {
		t.Fatalf("GetFleetMetrics(1h) failed: %+v", svcErr)
	}
	if res1h.Range != "1h" || res1h.Resolution != "1m" || len(res1h.Points) != 2 {
		t.Fatalf("unexpected 1h response: %+v", res1h)
	}
	if res1h.Points[0].TotalPlayers != 15 || res1h.Points[0].RunningServers != 4 ||
		res1h.Points[0].AvgTPS == nil || *res1h.Points[0].AvgTPS != 19.8 ||
		res1h.Points[0].AvgMSPT == nil || *res1h.Points[0].AvgMSPT != 14.5 {
		t.Fatalf("unexpected first point: %+v", res1h.Points[0])
	}
	if res1h.Points[1].AvgTPS != nil || res1h.Points[1].AvgMSPT != nil {
		t.Fatalf("expected nil TPS/MSPT for -1 sentinel, got %+v", res1h.Points[1])
	}

	res7d, svcErr := svc.GetFleetMetrics(context.Background(), "7d")
	if svcErr != nil {
		t.Fatalf("GetFleetMetrics(7d) failed: %+v", svcErr)
	}
	if res7d.Range != "7d" || res7d.Resolution != "1h" || len(res7d.Points) != 1 || res7d.Points[0].TotalPlayers != 42 {
		t.Fatalf("unexpected 7d response: %+v", res7d)
	}

	if _, badErr := svc.GetFleetMetrics(context.Background(), "99y"); badErr == nil || badErr.Code != "VALIDATION_ERROR" {
		t.Fatalf("expected VALIDATION_ERROR for invalid range, got %+v", badErr)
	}

	mdb.failQuery = "ListFleetMetricsSamples"
	if _, qErr := svc.GetFleetMetrics(context.Background(), "24h"); qErr == nil || qErr.Code != "FETCH_ERROR" {
		t.Fatalf("expected FETCH_ERROR on sample query failure, got %+v", qErr)
	}
	mdb.failQuery = "ListFleetMetricsHourly"
	if _, qErr := svc.GetFleetMetrics(context.Background(), "30d"); qErr == nil || qErr.Code != "FETCH_ERROR" {
		t.Fatalf("expected FETCH_ERROR on hourly query failure, got %+v", qErr)
	}
}
