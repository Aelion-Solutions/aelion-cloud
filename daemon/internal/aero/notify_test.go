package aero

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/profile"
)

func TestRoleString(t *testing.T) {
	if RoleString(cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY) != "lobby" {
		t.Fatal("lobby")
	}
	if RoleString(cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_TRY) != "try" {
		t.Fatal("try")
	}
	if RoleString(cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_BACKEND) != "backend" {
		t.Fatal("backend")
	}
}

func TestNotifyBackends_Success(t *testing.T) {
	var gotToken string
	var gotBody backendsBody
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/v1/backends" {
			t.Fatalf("unexpected %s %s", r.Method, r.URL.Path)
		}
		gotToken = r.Header.Get("X-Aero-Control-Token")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	tcpAddr, ok := srv.Listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatal("expected TCP addr")
	}

	const controlToken = "ctrl-token-fixture"
	cfg := Config{
		Control: Control{
			Enabled: true,
			Bind:    "127.0.0.1",
			Port:    tcpAddr.Port,
			Token:   controlToken,
		},
	}
	err := NotifyBackends(cfg, []BackendPayload{
		{Name: "lobby", Address: "10.0.0.1:25565", Role: "lobby"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotToken != controlToken {
		t.Fatalf("token = %q", gotToken)
	}
	if len(gotBody.Backends) != 1 || gotBody.Backends[0].Name != "lobby" {
		t.Fatalf("body = %+v", gotBody)
	}
}

func TestNotifyBackends_Unreachable(t *testing.T) {
	cfg := Config{
		Control: Control{
			Enabled: true,
			Bind:    "127.0.0.1",
			Port:    1,
			Token:   "x",
		},
	}
	if err := NotifyBackends(cfg, nil); err == nil {
		t.Fatal("expected error")
	}
}

func TestNotifyBackends_Disabled(t *testing.T) {
	cfg := Config{Control: Control{Enabled: false, Token: "x"}}
	if err := NotifyBackends(cfg, nil); err == nil {
		t.Fatal("expected error when disabled")
	}
}

func TestNotifyBackends_RejectsNonLoopback(t *testing.T) {
	cfg := Config{
		Control: Control{
			Enabled: true,
			Bind:    "8.8.8.8",
			Port:    25580,
			Token:   "x",
		},
	}
	if err := NotifyBackends(cfg, nil); err == nil {
		t.Fatal("expected error for non-loopback bind")
	}
}

func TestNotifyShutdown_Success(t *testing.T) {
	var gotToken string
	var gotMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		if r.URL.Path != "/v1/shutdown" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		gotToken = r.Header.Get("X-Aero-Control-Token")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	tcpAddr, ok := srv.Listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatal("expected TCP addr")
	}

	const controlToken = "ctrl-shutdown-token"
	cfg := Config{
		Control: Control{
			Enabled: true,
			Bind:    "127.0.0.1",
			Port:    tcpAddr.Port,
			Token:   controlToken,
		},
	}
	if err := NotifyShutdown(cfg); err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodPost {
		t.Fatalf("method = %q", gotMethod)
	}
	if gotToken != controlToken {
		t.Fatalf("token = %q", gotToken)
	}
}

func TestNotifyShutdown_Disabled(t *testing.T) {
	cfg := Config{Control: Control{Enabled: false, Token: "x"}}
	if err := NotifyShutdown(cfg); err == nil {
		t.Fatal("expected error when disabled")
	}
}

func TestEntriesToPayload(t *testing.T) {
	joinable := true
	got := EntriesToPayload([]profile.BackendEntry{
		{
			Name: "a", Address: "1:1", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY,
			GroupID: "g1", PlayerDistribution: "round_robin", MaxPlayers: 20, CurrentPlayers: 3,
			Joinable: true, HasJoinable: true,
		},
		{Name: "", Address: "2:2"},
	})
	if len(got) != 1 || got[0].Role != "lobby" {
		t.Fatalf("%+v", got)
	}
	if got[0].GroupID != "g1" || got[0].PlayerDistribution != "round_robin" {
		t.Fatalf("group CT fields: %+v", got[0])
	}
	if got[0].Joinable == nil || *got[0].Joinable != joinable {
		t.Fatalf("joinable: %+v", got[0].Joinable)
	}
}

func TestNotifyListPlayers_Success(t *testing.T) {
	var gotToken string
	var gotMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		if r.URL.Path != "/v1/players" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		gotToken = r.Header.Get("X-Aero-Control-Token")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"players":[{"uuid":"u-1","name":"Steve"}]}`))
	}))
	defer srv.Close()

	tcpAddr, ok := srv.Listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatal("expected TCP addr")
	}

	const controlToken = "ctrl-list-token"
	cfg := Config{
		Control: Control{
			Enabled: true,
			Bind:    "127.0.0.1",
			Port:    tcpAddr.Port,
			Token:   controlToken,
		},
	}
	players, err := NotifyListPlayers(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodGet {
		t.Fatalf("method = %q", gotMethod)
	}
	if gotToken != controlToken {
		t.Fatalf("token = %q", gotToken)
	}
	if len(players) != 1 || players[0].UUID != "u-1" || players[0].Name != "Steve" {
		t.Fatalf("players = %+v", players)
	}
}

func TestNotifyListPlayers_Disabled(t *testing.T) {
	cfg := Config{Control: Control{Enabled: false, Token: "x"}}
	if _, err := NotifyListPlayers(cfg); err == nil {
		t.Fatal("expected error when disabled")
	}
}

func TestNotifyFleetNotify_Success(t *testing.T) {
	var gotToken string
	var gotBody fleetNotifyBody
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/fleet-notify" {
			t.Fatalf("unexpected %s %s", r.Method, r.URL.Path)
		}
		gotToken = r.Header.Get("X-Aero-Control-Token")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	tcpAddr, ok := srv.Listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatal("expected TCP addr")
	}

	const controlToken = "ctrl-fleet-token"
	cfg := Config{
		Control: Control{
			Enabled: true,
			Bind:    "127.0.0.1",
			Port:    tcpAddr.Port,
			Token:   controlToken,
		},
	}
	err := NotifyFleetNotify(cfg, []FleetNotifyEvent{
		{ID: "srv-1", Name: "Lobby", Status: "running", GroupID: "g-1", GroupName: "Survival"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotToken != controlToken {
		t.Fatalf("token = %q", gotToken)
	}
	if len(gotBody.Events) != 1 {
		t.Fatalf("events = %+v", gotBody.Events)
	}
	ev := gotBody.Events[0]
	if ev.ID != "srv-1" || ev.Name != "Lobby" || ev.Status != "running" || ev.GroupID != "g-1" || ev.GroupName != "Survival" {
		t.Fatalf("event = %+v", ev)
	}
}

func TestNotifyFleetNotify_EmptyEvents(t *testing.T) {
	cfg := Config{
		Control: Control{
			Enabled: true,
			Bind:    "127.0.0.1",
			Port:    1,
			Token:   "x",
		},
	}
	if err := NotifyFleetNotify(cfg, nil); err != nil {
		t.Fatalf("empty events should no-op: %v", err)
	}
}

func TestNotifyFleetNotify_Disabled(t *testing.T) {
	cfg := Config{Control: Control{Enabled: false, Token: "x"}}
	if err := NotifyFleetNotify(cfg, []FleetNotifyEvent{{ID: "srv-1", Name: "Lobby", Status: "stopped"}}); err == nil {
		t.Fatal("expected error when disabled")
	}
}
