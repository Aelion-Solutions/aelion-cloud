package profile

import (
	"strings"
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

func TestEnsureProxyListenPortVelocity(t *testing.T) {
	dir := t.TempDir()
	if err := writeServerFile(dir, "velocity.toml", []byte("bind = \"0.0.0.0:25577\"\nmotd = \"x\"\n")); err != nil {
		t.Fatal(err)
	}
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	if err := p.EnsureProxyListenPort(dir, 25599); err != nil {
		t.Fatal(err)
	}
	data, err := paths.ReadFileUnder(dir, "velocity.toml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `bind = "0.0.0.0:25599"`) {
		t.Fatalf("bind not updated: %s", data)
	}
}

func TestEnsureProxyListenPortVelocity_SingleQuoted(t *testing.T) {
	dir := t.TempDir()
	// go-toml emits single-quoted strings; helpers must replace, not prepend.
	if err := writeServerFile(dir, "velocity.toml", []byte("bind = '0.0.0.0:25577'\nmotd = 'x'\n")); err != nil {
		t.Fatal(err)
	}
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	if err := p.EnsureProxyListenPort(dir, 25599); err != nil {
		t.Fatal(err)
	}
	data, err := paths.ReadFileUnder(dir, "velocity.toml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if strings.Count(s, "bind =") != 1 {
		t.Fatalf("duplicate bind keys: %s", s)
	}
	if !strings.Contains(s, `bind = "0.0.0.0:25599"`) && !strings.Contains(s, `bind = '0.0.0.0:25599'`) {
		t.Fatalf("bind not updated: %s", s)
	}
}

func TestEnsureProxyListenPortBungee(t *testing.T) {
	dir := t.TempDir()
	if err := writeServerFile(dir, "config.yml", []byte("listeners:\n- host: 0.0.0.0:25577\n  max_players: 100\n")); err != nil {
		t.Fatal(err)
	}
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD)
	if err := p.EnsureProxyListenPort(dir, 25600); err != nil {
		t.Fatal(err)
	}
	data, err := paths.ReadFileUnder(dir, "config.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "host: 0.0.0.0:25600") {
		t.Fatalf("host not updated: %s", data)
	}
}
