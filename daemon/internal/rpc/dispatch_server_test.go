package rpc

import (
	"sync"
	"testing"
	"time"

	services "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/services"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/server"
)

func TestHandleConsoleCommand_RespondsOK(t *testing.T) {
	var success bool
	handleConsoleCommand(&services.ControlEvent_ConsoleCommand{
		ConsoleCommand: &cloudv2.ConsoleCommand{ServerId: "missing", Command: "say hi"},
	}, func(ok bool, _ string, _ any) { success = ok })
	if !success {
		t.Fatal("expected success response")
	}
}

func TestHandleStartServer_Accepts(t *testing.T) {
	done := make(chan struct{})
	handleStartServer(&services.ControlEvent_StartServer{
		StartServer: &cloudv2.ServerStartConfig{
			Id: "srv-dispatch-start", Name: "Test", Port: 25565, Memory: 1024, JavaPath: "java",
		},
	}, func(ok bool, _ string, payload any) {
		if !ok {
			t.Error("expected accepted")
		}
		m, _ := payload.(map[string]bool)
		if m == nil || !m["accepted"] {
			t.Error("expected accepted payload")
		}
		close(done)
	})
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout")
	}
	time.Sleep(50 * time.Millisecond)
}

func TestHandleKillServer_RespondsOK(t *testing.T) {
	var success bool
	handleKillServer(&services.ControlEvent_KillServer{
		KillServer: &services.ServerIdRequest{ServerId: "missing"},
	}, func(ok bool, _ string, _ any) { success = ok })
	if !success {
		t.Fatal("expected success")
	}
}

func TestHandleDeleteServer_NotFound(t *testing.T) {
	var success bool
	var errMsg string
	handleDeleteServer(&services.ControlEvent_DeleteServer{
		DeleteServer: &services.ServerIdRequest{ServerId: "missing-dispatch-delete"},
	}, func(ok bool, msg string, _ any) {
		success = ok
		errMsg = msg
	})
	if success {
		t.Fatal("expected failure for missing server")
	}
	if errMsg == "" {
		t.Fatal("expected error message")
	}
}

func TestHandleStopServer_AcceptsImmediately(t *testing.T) {
	done := make(chan struct{})
	handleStopServer(&services.ControlEvent_StopServer{
		StopServer: &services.ServerIdRequest{ServerId: "missing-dispatch-stop"},
	}, func(ok bool, _ string, payload any) {
		if !ok {
			t.Error("expected accepted")
		}
		m, _ := payload.(map[string]bool)
		if m == nil || !m["accepted"] {
			t.Error("expected accepted payload")
		}
		close(done)
	})
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for respond")
	}
	time.Sleep(50 * time.Millisecond)
}

func TestHandleRestartServer_AcceptsImmediately(t *testing.T) {
	done := make(chan struct{})
	handleRestartServer(&services.ControlEvent_RestartServer{
		RestartServer: &services.ServerIdRequest{ServerId: "missing-dispatch-restart"},
	}, func(ok bool, _ string, _ any) {
		if !ok {
			t.Error("expected accepted")
		}
		close(done)
	})
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout")
	}
	time.Sleep(50 * time.Millisecond)
}

func TestHandleCleanupOrphans(t *testing.T) {
	var mu sync.Mutex
	var called bool
	handleCleanupOrphans(&services.ControlEvent_CleanupOrphans{
		CleanupOrphans: &services.CleanupOrphanServersRequest{
			ActiveServerIds: []string{"a"},
			DryRun:          true,
		},
	}, func(_ bool, _ string, _ any) {
		mu.Lock()
		called = true
		mu.Unlock()
	})
	mu.Lock()
	defer mu.Unlock()
	if !called {
		t.Fatal("expected respond")
	}
}

func TestHandleProvisionServer_Accepts(t *testing.T) {
	done := make(chan struct{})
	handleProvisionServer(&services.ControlEvent_ProvisionServer{
		ProvisionServer: &services.ProvisionServerRequest{
			ServerId:  "srv-test-prov-dispatch",
			Name:      "Test",
			Software:  cloudv2.ServerSoftware_SERVER_SOFTWARE_UNSPECIFIED,
			Version:   "1.21.1",
			Memory:    1024,
			Port:      25565,
			AutoStart: false,
		},
	}, nil, func(ok bool, _ string, payload any) {
		if !ok {
			t.Error("expected accepted")
		}
		m, _ := payload.(map[string]bool)
		if m == nil || !m["accepted"] {
			t.Error("expected accepted payload")
		}
		close(done)
	})
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout")
	}
	time.Sleep(150 * time.Millisecond)
}

// Ensure server.Default remains usable after parallel-ish handler tests.
func TestHandleStopServer_UsesDefaultManager(t *testing.T) {
	if server.Default == nil {
		t.Fatal("server.Default must be set")
	}
}
