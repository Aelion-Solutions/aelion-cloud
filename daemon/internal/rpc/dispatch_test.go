package rpc

import (
	"context"
	"strconv"
	"strings"
	"testing"

	services "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/services"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

func init() {
	log.InitTest()
}

// --- sendControlResponse tests ---

func TestSendControlResponse_Success(t *testing.T) {
	var received *services.DaemonEvent
	push := func(ev *services.DaemonEvent) {
		received = ev
	}
	sendControlResponse(push, "corr-123", true, "", nil)

	if received == nil {
		t.Fatal("no event pushed")
	}
	resp := received.GetControlResponse()
	if resp == nil {
		t.Fatal("event is not a ControlResponse")
	}
	if resp.CorrelationId != "corr-123" {
		t.Errorf("correlationId = %q, want %q", resp.CorrelationId, "corr-123")
	}
	if !resp.Success {
		t.Error("Success = false, want true")
	}
	if resp.Error != nil {
		t.Errorf("Error = %v, want nil", resp.Error)
	}
}

func TestSendControlResponse_Error(t *testing.T) {
	var received *services.DaemonEvent
	push := func(ev *services.DaemonEvent) {
		received = ev
	}
	sendControlResponse(push, "corr-456", false, "something went wrong", nil)

	resp := received.GetControlResponse()
	if resp.Success {
		t.Error("Success = true, want false")
	}
	if resp.Error == nil || *resp.Error != "something went wrong" {
		t.Errorf("Error = %v, want %q", resp.Error, "something went wrong")
	}
}

func TestSendControlResponse_WithPayload(t *testing.T) {
	var received *services.DaemonEvent
	push := func(ev *services.DaemonEvent) {
		received = ev
	}
	payload := map[string]string{"key": "value"}
	sendControlResponse(push, "corr-789", true, "", payload)

	resp := received.GetControlResponse()
	if len(resp.PayloadJson) == 0 {
		t.Error("PayloadJson is empty")
	}
}

func TestSendControlResponse_ProtoPayloadUsesCamelCase(t *testing.T) {
	var received *services.DaemonEvent
	push := func(ev *services.DaemonEvent) {
		received = ev
	}
	sendControlResponse(push, "corr-check", true, "", &cloudv2.CheckTemplateResponse{
		Exists: true,
		InSync: true,
	})

	resp := received.GetControlResponse()
	if resp == nil {
		t.Fatal("event is not a ControlResponse")
	}
	raw := string(resp.PayloadJson)
	if !strings.Contains(raw, `"inSync":true`) {
		t.Fatalf("expected camelCase inSync in payload, got %s", raw)
	}
	if strings.Contains(raw, `"in_sync"`) {
		t.Fatalf("did not expect snake_case in_sync in payload, got %s", raw)
	}
	if !strings.Contains(raw, `"exists":true`) {
		t.Fatalf("expected exists=true in payload, got %s", raw)
	}
}

// --- HandleControlEvent routing tests ---

func TestHandleControlEvent_Ping(t *testing.T) {
	var received *services.DaemonEvent
	dc := &DispatchContext{
		Push: func(ev *services.DaemonEvent) {
			received = ev
		},
	}
	event := &services.ControlEvent{
		CorrelationId: strPtr("ping-test"),
		Event:         &services.ControlEvent_Ping{Ping: &services.Ping{}},
	}
	err := HandleControlEvent(context.Background(), event, dc)
	if err != nil {
		t.Fatalf("HandleControlEvent() error: %v", err)
	}
	if received == nil {
		t.Fatal("no response pushed")
	}
	resp := received.GetControlResponse()
	if resp == nil {
		t.Fatal("response is not a ControlResponse")
	}
	if !resp.Success {
		t.Error("ping response should be successful")
	}
	if resp.CorrelationId != "ping-test" {
		t.Errorf("correlationId = %q, want %q", resp.CorrelationId, "ping-test")
	}
}

func TestHandleControlEvent_UnknownType(t *testing.T) {
	var received *services.DaemonEvent
	dc := &DispatchContext{
		Push: func(ev *services.DaemonEvent) {
			received = ev
		},
	}
	// nil event type triggers default case.
	event := &services.ControlEvent{
		CorrelationId: strPtr("unknown-test"),
		Event:         nil,
	}
	err := HandleControlEvent(context.Background(), event, dc)
	if err != nil {
		t.Fatalf("HandleControlEvent() error: %v", err)
	}
	if received == nil {
		t.Fatal("no response pushed for unknown event")
	}
	resp := received.GetControlResponse()
	if resp.Success {
		t.Error("unknown event should fail")
	}
	if resp.Error == nil || *resp.Error != "unsupported control event" {
		t.Errorf("Error = %v, want %q", resp.Error, "unsupported control event")
	}
}

func TestHandleControlEvent_AuthRevoked(t *testing.T) {
	var revokedReason string
	dc := &DispatchContext{
		Push:          func(ev *services.DaemonEvent) {},
		OnAuthRevoked: func(reason string) { revokedReason = reason },
	}
	event := &services.ControlEvent{
		CorrelationId: strPtr("auth-test"),
		Event: &services.ControlEvent_AuthRevoked{
			AuthRevoked: &services.AuthRevoked{Reason: "key expired"},
		},
	}
	err := HandleControlEvent(context.Background(), event, dc)
	if err != nil {
		t.Fatalf("HandleControlEvent() error: %v", err)
	}
	if revokedReason != "key expired" {
		t.Errorf("revoked reason = %q, want %q", revokedReason, "key expired")
	}
}

func TestControlEventName(t *testing.T) {
	cases := []struct {
		name string
		ev   *services.ControlEvent
		want string
	}{
		{name: "nil", ev: nil, want: "unknown"},
		{name: "empty", ev: &services.ControlEvent{}, want: "empty"},
		{
			name: "ping",
			ev:   &services.ControlEvent{Event: &services.ControlEvent_Ping{Ping: &services.Ping{}}},
			want: "ping",
		},
		{
			name: "ensure_aero_config",
			ev: &services.ControlEvent{
				Event: &services.ControlEvent_EnsureAeroConfig{
					EnsureAeroConfig: &cloudv2.EnsureAeroConfigRequest{ServerId: "s1"},
				},
			},
			want: "ensure_aero_config",
		},
		{
			name: "write_file",
			ev: &services.ControlEvent{
				Event: &services.ControlEvent_WriteFile{
					WriteFile: &cloudv2.WriteFileRequest{ServerId: "s1", Path: "a.txt"},
				},
			},
			want: "write_file",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := controlEventName(tc.ev); got != tc.want {
				t.Fatalf("controlEventName() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHandleControlEvent_MissingCorrelationID(t *testing.T) {
	pushCalled := false
	dc := &DispatchContext{
		Push: func(ev *services.DaemonEvent) {
			pushCalled = true
		},
	}
	event := &services.ControlEvent{
		CorrelationId: nil,
		Event:         &services.ControlEvent_Ping{Ping: &services.Ping{}},
	}
	// Should not panic, just log a warning and not push.
	err := HandleControlEvent(context.Background(), event, dc)
	if err != nil {
		t.Fatalf("HandleControlEvent() error: %v", err)
	}
	if pushCalled {
		t.Error("push should not be called when correlationId is empty")
	}
}

// --- strPtr tests ---

func TestStrPtr(t *testing.T) {
	if strPtr("") != nil {
		t.Error("strPtr(\"\") should return nil")
	}
	p := strPtr("hello")
	if p == nil || *p != "hello" {
		t.Errorf("strPtr(\"hello\") = %v, want *\"hello\"", p)
	}
}

// --- strconvFormatInt tests ---

func TestStrconvFormatInt(t *testing.T) {
	if got := strconvFormatInt(123); got != "123" {
		t.Errorf("strconvFormatInt(123) = %q, want %q", got, "123")
	}
	if got := strconvFormatInt(0); got != "0" {
		t.Errorf("strconvFormatInt(0) = %q, want %q", got, "0")
	}
	if got := strconvFormatInt(-1); got != strconv.FormatInt(-1, 10) {
		t.Errorf("strconvFormatInt(-1) = %q", got)
	}
}
