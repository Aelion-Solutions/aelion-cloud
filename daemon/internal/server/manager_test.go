package server_test

import (
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/profile"
)

func TestProfileReadyLineUsedByManagerLogic(t *testing.T) {
	// Mirrors readOutput ready detection without starting a JVM.
	velocity := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	if !velocity.IsReadyLine("Done (0.5s)!") {
		t.Fatal("velocity should become RUNNING on Done line without For help")
	}
	paper := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER)
	if !paper.IsReadyLine(`Done (0.5s)! For help, type "help"`) {
		t.Fatal("paper should require help text in ready line")
	}
}
