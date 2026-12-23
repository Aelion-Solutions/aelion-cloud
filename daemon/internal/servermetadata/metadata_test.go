package servermetadata_test

import (
	"path/filepath"
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/servermetadata"
)

func TestWriteReadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	config.C.Paths.Servers = dir
	serverID := "srv-test"
	if err := fsperm.MkdirAll(filepath.Join(dir, serverID)); err != nil {
		t.Fatal(err)
	}
	rec := servermetadata.Record{
		Software:   cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY,
		Port:       25577,
		MaxPlayers: 50,
	}
	if err := servermetadata.Write(serverID, rec); err != nil {
		t.Fatal(err)
	}
	got, err := servermetadata.Read(serverID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Software != rec.Software || got.Port != rec.Port || got.MaxPlayers != rec.MaxPlayers {
		t.Fatalf("got %+v want %+v", got, rec)
	}
}

func TestLoadFallback(t *testing.T) {
	dir := t.TempDir()
	config.C.Paths.Servers = dir
	got := servermetadata.Load("missing-server", 25566)
	if got.Software != cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER {
		t.Fatalf("expected paper fallback, got %v", got.Software)
	}
	if got.Port != 25566 {
		t.Fatalf("expected port 25566, got %d", got.Port)
	}
}
