package profile_test

import (
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/profile"
)

func TestForSoftware_SpigotFallsBackToJavaDedicated(t *testing.T) {
	// Spigot is no longer directly supported, but should still get a valid profile
	// via the default case (returns javaDedicated).
	p := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_SPIGOT)
	if p == nil {
		t.Fatal("ForSoftware(SPIGOT) returned nil")
	}
	if p.Kind != profile.KindJavaDedicated {
		t.Errorf("SPIGOT kind = %v, want KindJavaDedicated", p.Kind)
	}
	if p.StopCommand != "stop" {
		t.Errorf("SPIGOT stop = %q, want %q", p.StopCommand, "stop")
	}
}

func TestForSoftware_UnspecifiedFallsBackToJavaDedicated(t *testing.T) {
	p := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_UNSPECIFIED)
	if p == nil {
		t.Fatal("ForSoftware(UNSPECIFIED) returned nil")
	}
	if p.Kind != profile.KindJavaDedicated {
		t.Errorf("UNSPECIFIED kind = %v, want KindJavaDedicated", p.Kind)
	}
}

func TestForSoftware_AllSupportedTypes(t *testing.T) {
	supported := []struct {
		sw   cloudv2.ServerSoftware
		kind profile.Kind
	}{
		{cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, profile.KindJavaDedicated},
		{cloudv2.ServerSoftware_SERVER_SOFTWARE_VANILLA, profile.KindJavaDedicated},
		{cloudv2.ServerSoftware_SERVER_SOFTWARE_FORGE, profile.KindJavaDedicated},
		{cloudv2.ServerSoftware_SERVER_SOFTWARE_FABRIC, profile.KindJavaDedicated},
		{cloudv2.ServerSoftware_SERVER_SOFTWARE_CUSTOM, profile.KindJavaDedicated},
		{cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY, profile.KindProxy},
		{cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD, profile.KindProxy},
	}
	for _, tt := range supported {
		t.Run(tt.sw.String(), func(t *testing.T) {
			p := profile.ForSoftware(tt.sw)
			if p == nil {
				t.Fatal("returned nil profile")
			}
			if p.Kind != tt.kind {
				t.Errorf("kind = %v, want %v", p.Kind, tt.kind)
			}
		})
	}
}

func TestIsProxySoftware_AllKnownTypes(t *testing.T) {
	proxies := []cloudv2.ServerSoftware{
		cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY,
		cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD,
	}
	nonProxies := []cloudv2.ServerSoftware{
		cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
		cloudv2.ServerSoftware_SERVER_SOFTWARE_VANILLA,
		cloudv2.ServerSoftware_SERVER_SOFTWARE_FORGE,
		cloudv2.ServerSoftware_SERVER_SOFTWARE_FABRIC,
		cloudv2.ServerSoftware_SERVER_SOFTWARE_CUSTOM,
	}

	for _, sw := range proxies {
		if !profile.IsProxySoftware(sw) {
			t.Errorf("IsProxySoftware(%s) = false, want true", sw.String())
		}
	}
	for _, sw := range nonProxies {
		if profile.IsProxySoftware(sw) {
			t.Errorf("IsProxySoftware(%s) = true, want false", sw.String())
		}
	}
}

func TestBuildLaunchArgs_CapsXmsAt512MB(t *testing.T) {
	p := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER)
	args := p.BuildLaunchArgs("server.jar", profile.LaunchInput{Memory: 4096})

	foundXms := false
	for _, arg := range args {
		if arg == "-Xms512M" {
			foundXms = true
		}
		if arg == "-Xms4096M" {
			t.Fatal("Xms should be capped at 512MB, got -Xms4096M")
		}
	}
	if !foundXms {
		t.Error("expected -Xms512M in launch args")
	}
}

func TestBuildLaunchArgs_SmallMemoryDoesNotCap(t *testing.T) {
	p := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER)
	args := p.BuildLaunchArgs("server.jar", profile.LaunchInput{Memory: 256})

	foundXms := false
	for _, arg := range args {
		if arg == "-Xms256M" {
			foundXms = true
		}
	}
	if !foundXms {
		t.Error("expected -Xms256M for memory <= 512")
	}
}

func TestBuildLaunchArgs_IncludesJarAndMemory(t *testing.T) {
	p := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER)
	args := p.BuildLaunchArgs("custom.jar", profile.LaunchInput{Memory: 2048})

	foundJar := false
	foundXmx := false
	for i, arg := range args {
		if arg == "-jar" && i+1 < len(args) && args[i+1] == "custom.jar" {
			foundJar = true
		}
		if arg == "-Xmx2048M" {
			foundXmx = true
		}
	}
	if !foundJar {
		t.Error("launch args missing -jar custom.jar")
	}
	if !foundXmx {
		t.Error("launch args missing -Xmx2048M")
	}
}

func TestBuildLaunchArgs_IncludesCustomJvmArgs(t *testing.T) {
	p := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER)
	args := p.BuildLaunchArgs("server.jar", profile.LaunchInput{
		Memory:  1024,
		JvmArgs: []string{"-XX:+UseG1GC", "-Dsome.property=value"},
	})

	foundG1 := false
	foundProp := false
	for _, arg := range args {
		if arg == "-XX:+UseG1GC" {
			foundG1 = true
		}
		if arg == "-Dsome.property=value" {
			foundProp = true
		}
	}
	if !foundG1 {
		t.Error("custom JVM arg -XX:+UseG1GC not found")
	}
	if !foundProp {
		t.Error("custom JVM arg -Dsome.property=value not found")
	}
}
