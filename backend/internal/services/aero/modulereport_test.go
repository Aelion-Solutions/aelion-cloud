package aero

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func parseReport(t *testing.T, raw string) *ModuleReport {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		t.Fatal(err)
	}
	return ParseModuleReport(body)
}

func TestParseModuleReport(t *testing.T) {
	if r := parseReport(t, `{"motd":"hi"}`); r != nil {
		t.Fatalf("no module fields means no report, got %+v", r)
	}
	if r := parseReport(t, `{"modules":[]}`); r == nil || len(r.Modules) != 0 {
		t.Fatalf("an empty list is a report, got %+v", r)
	}
	r := parseReport(t, `{"aeroVersion":"0.7.3","moduleApi":1,"modulesError":"schema 2","modules":[
		{"id":"signs","version":"0.4.1","state":"loaded"},
		{"id":"party","version":"1.0.0","state":"exploded","reason":"`+strings.Repeat("x", 400)+`"},
		{"version":"1"}, 5]}`)
	if r.AeroVersion != "0.7.3" || r.ModuleAPI != 1 || r.Error != "schema 2" || len(r.Modules) != 2 {
		t.Fatalf("report = %+v", r)
	}
	if m := r.Modules[1]; m.State != "failed" || len(m.Reason) != 256 {
		t.Fatalf("module = %+v", m)
	}
}

func TestModuleReportIsNotCarriedOver(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	svc := &Service{redis: rdb}
	ctx := context.Background()
	motd := "hi"

	// A proxy sends only the module fields. That must not create an empty status.
	svc.RecordAeroSelfStatus(ctx, "proxy", AeroSelfStatusBody{Modules: parseReport(t, `{"modules":[{"id":"party","version":"1","state":"loaded"}]}`)})
	if got := svc.ModuleReports(ctx, "proxy", "other"); len(got) != 1 || got["proxy"].Modules[0].State != "loaded" {
		t.Fatalf("reports = %+v", got)
	}
	if _, ok := svc.GetAeroSelfStatus(ctx, "proxy"); ok {
		t.Fatal("a modules-only push must not store a self status")
	}

	svc.RecordAeroSelfStatus(ctx, "proxy", AeroSelfStatusBody{Motd: &motd})
	if got := svc.ModuleReports(ctx, "proxy"); len(got) != 0 {
		t.Fatalf("a push without module fields must remove the report: %+v", got)
	}
}
