package rpc

import (
	"strings"
	"testing"

	services "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/services"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
)

func TestHandleReplaceServerJar_MissingServerID(t *testing.T) {
	var got captureRespond
	handleReplaceServerJar(&services.ControlEvent_ReplaceServerJar{
		ReplaceServerJar: &cloudv2.ReplaceServerJarRequest{
			Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
			Version:  "1.21.1",
		},
	}, got.fn)
	if !got.called || got.ok {
		t.Fatalf("expected failure, ok=%v called=%v", got.ok, got.called)
	}
	if !strings.Contains(got.errMsg, "server_id") {
		t.Fatalf("err = %q", got.errMsg)
	}
}

func TestHandleReplaceServerJar_MissingDirectoryFails(t *testing.T) {
	setupServersRoot(t)

	var got captureRespond
	handleReplaceServerJar(&services.ControlEvent_ReplaceServerJar{
		ReplaceServerJar: &cloudv2.ReplaceServerJarRequest{
			ServerId: "missing-dir",
			Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
			Version:  "1.21.1",
		},
	}, got.fn)
	if !got.called || got.ok {
		t.Fatalf("expected failure for missing server dir, ok=%v err=%q", got.ok, got.errMsg)
	}
	if got.errMsg == "" {
		t.Fatal("expected error message")
	}
}
