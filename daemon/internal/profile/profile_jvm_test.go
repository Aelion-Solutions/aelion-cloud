package profile_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/profile"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func TestValidateJvmArgs_AllowsLegitimateMinecraftFlags(t *testing.T) {
	aikarAndZGC := []string{
		"-XX:+UseG1GC",
		"-XX:+ParallelRefProcEnabled",
		"-XX:MaxGCPauseMillis=200",
		"-XX:+UnlockExperimentalVMOptions",
		"-XX:+DisableExplicitGC",
		"-XX:+AlwaysPreTouch",
		"-XX:G1NewSizePercent=30",
		"-XX:G1MaxNewSizePercent=40",
		"-XX:G1HeapRegionSize=8M",
		"-XX:G1ReservePercent=20",
		"-XX:G1HeapWastePercent=5",
		"-XX:G1MixedGCCountTarget=4",
		"-XX:InitiatingHeapOccupancyPercent=15",
		"-XX:G1MixedGCLiveThresholdPercent=90",
		"-XX:G1RSetUpdatingPauseTimePercent=5",
		"-XX:SurvivorRatio=32",
		"-XX:+PerfDisableSharedMem",
		"-XX:MaxTenuringThreshold=1",
		"-XX:ReservedCodeCacheSize=256M",
		"-XX:InitialCodeCacheSize=64M",
		"-XX:ParallelGCThreads=8",
		"-XX:ConcGCThreads=4",
		"-XX:CICompilerCount=4",
		"-XX:+UseZGC",
		"-XX:+ZGenerational",
		"-Dusing.aikars.flags=https://mcflags.emc.gs",
		"-Daikars.new.flags=true",
		"-Dfile.encoding=UTF-8",
		"-Dterminal.jline=false",
		"-Dterminal.ansi=true",
		"-Dpaper.playerconnection.keepalive=60",
		"-DPaper.IgnoreJavaVersion=true",
		"-Dcom.mojang.eula.agree=true",
		"-Djava.awt.headless=true",
		"-Duser.timezone=UTC",
		"--add-modules=jdk.incubator.vector",
		"--add-opens=java.base/java.lang=ALL-UNNAMED",
		"--add-exports=java.base/sun.nio.ch=ALL-UNNAMED",
		"--enable-native-access=ALL-UNNAMED",
		"-server",
	}
	if err := profile.ValidateJvmArgs(aikarAndZGC); err != nil {
		t.Fatalf("legitimate Minecraft/Paper/Velocity JVM flags rejected: %v", err)
	}
}

func TestValidateJvmArg_BlocksRCEAndQuotaBypassFlags(t *testing.T) {
	blocked := []string{
		"",
		"not-a-flag",
		"-Xmx8G",
		"-Xmx4096M",
		"-Xms512M",
		"-Xms1G",
		"-XX:MaxHeapSize=8G",
		"-XX:InitialHeapSize=2G",
		"-XX:MaxRAMPercentage=95",
		"-XX:OnOutOfMemoryError=sh -c id",
		"-XX:OnOutOfMemoryError=/bin/sh",
		"-XX:OnError=/tmp/pwn.sh",
		"-XX:ErrorFile=/etc/cron.d/pwn",
		"-XX:HeapDumpPath=/tmp/dump.hprof",
		"-XX:StartFlightRecording=filename=/tmp/r.jfr",
		"-XX:FlightRecorderOptions=repository=/tmp",
		"-XX:FlagsFile=/etc/passwd",
		"-XX:SharedArchiveFile=/tmp/app.jsa",
		"-XX:+UnlockDiagnosticVMOptions",
		"-javaagent:/tmp/evil.jar",
		"-agentlib:jdwp=transport=dt_socket,server=y,suspend=n,address=*:5005",
		"-agentpath:/tmp/evil.so",
		"-Xbootclasspath/a:/tmp/evil.jar",
		"-Xpatch:java.base=/tmp/evil",
		"-Xlog:gc*:file=/etc/cron.d/evil",
		"@/etc/passwd",
		"@args.txt",
		"-Djava.security.manager=allow",
		"-Djava.security.policy=/tmp/all.policy",
		"-Djavax.net.ssl.trustStore=/tmp/evil.jks",
		"-Dhttp.proxyHost=127.0.0.1",
		"-Dhttps.proxyHost=169.254.169.254",
		"-DsocksProxyHost=10.0.0.1",
		"-Djava.library.path=/tmp",
		"-Djavax.script.engine=evil",
		"-Dio.netty.native.workdir=/tmp/evil",
		"-Dorg.sqlite.lib.path=/tmp/evil",
		"-Dorg.sqlite.lib.name=evil.so",
		"-Dlibrary.jansi.path=/tmp/evil",
		"-Dlibrary.jansi.name=evil.so",
		"-Dorg.lwjgl.librarypath=/tmp/evil",
		"-Dorg.apache.commons.logging.LogFactory=com.evil.Factory",
		"-Dcom.sun.management.jmxremote.port=9999",
		"-Dlog4j2.configurationFile=/etc/passwd",
		"-Dlog4j2.formatMsgNoLookups=false",
		"-Dlog4j2.formatMsgNoLookups=true",
		"-Dminecraft.api.env=custom",
		"-Dminecraft.api.session.host=http://127.0.0.1:8080",
		"-Dmojang.auth.host=https://attacker.example",
		"-Dio.netty.maxDirectMemory=999999999999",
		"-Dio.netty.eventLoopThreads=99999",
		"-Dorg.sqlite.tmpdir=/tmp",
		"-Dorg.apache.logging.log4j.level=DEBUG",
		"-Djdk.internal.foo=bar",
		"-Dcustom.endpoint=http://127.0.0.1:8080",
		"-XX:ReservedCodeCacheSize=100G",
		"-XX:InitialCodeCacheSize=1G",
		"-XX:ParallelGCThreads=99999",
		"-XX:ParallelGCThreads=1k",
		"-XX:ConcGCThreads=33",
		"-XX:CICompilerCount=64",
		"-XX:MaxGCPauseMillis=0",
		"-XX:MaxGCPauseMillis=10001",
		"-Duser.home=/root",
		"-Dpaper.foo=../../etc/passwd",
		"-XX:+UseG1GC;id",
		"-XX:+UseG1GC|cat",
		"-XX:+UseG1GC$(id)",
		"-XX:+UseG1GC`id`",
		"-XX:+UseG1GC\n-Xmx16G",
		"-XX:+UseG1GC\x00",
		"-cp",
		"-classpath",
		"--patch-module=java.base=/tmp",
		"-XX:MaxGCPauseMillis=200;rm",
		"-XX:+UnknownDangerousFlag",
	}

	for _, flag := range blocked {
		if err := profile.ValidateJvmArg(flag); err == nil {
			t.Errorf("ValidateJvmArg(%q) = nil, expected rejection", flag)
		}
	}
}

func TestValidateJvmArgs_TooManyFlagsRejected(t *testing.T) {
	many := make([]string, 65)
	for i := range many {
		many[i] = "-XX:+UseG1GC"
	}
	if err := profile.ValidateJvmArgs(many); err == nil {
		t.Fatal("expected error when exceeding max JVM args count")
	}
}

func TestBuildLaunchArgs_FiltersUnsafeJvmArgs(t *testing.T) {
	p := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER)
	args := p.BuildLaunchArgs("server.jar", profile.LaunchInput{
		Memory: 2048,
		JvmArgs: []string{
			"-XX:+UseG1GC",
			"-Xmx16G",
			"-XX:OnOutOfMemoryError=/bin/sh",
			"-javaagent:/tmp/evil.jar",
			"@/etc/passwd",
			"-Dfile.encoding=UTF-8",
		},
	})

	if !slices.Contains(args, "-Xmx2048M") {
		t.Fatalf("expected daemon-enforced -Xmx2048M in %v", args)
	}
	if !slices.Contains(args, "-XX:+UseG1GC") || !slices.Contains(args, "-Dfile.encoding=UTF-8") {
		t.Fatalf("expected safe flags retained in %v", args)
	}
	for _, a := range args {
		if a == "-Xmx16G" || strings.HasPrefix(a, "-XX:OnOutOfMemoryError") || strings.HasPrefix(a, "-javaagent") || strings.HasPrefix(a, "@") {
			t.Fatalf("unsafe flag leaked into launch args: %q in %v", a, args)
		}
	}
}

func TestValidateServerArgsAndBuildLaunchArgsFiltering(t *testing.T) {
	if err := profile.ValidateServerArgs([]string{"nogui", "--nogui", "--noconsole", "--forceUpgrade", "--eraseCache"}); err != nil {
		t.Fatalf("safe server args rejected: %v", err)
	}
	for _, bad := range []string{
		"--plugins", "-P", "--plugins=../other/plugins", "--config", "-c",
		"--world-dir", "-W", "--bukkit-settings", "--spigot-settings",
		"--paper-settings", "--universe", "--port", "-p", "--host", "-h",
		"--online-mode", "-o", "../escape",
	} {
		if err := profile.ValidateServerArg(bad); err == nil {
			t.Errorf("ValidateServerArg(%q) = nil, want rejection", bad)
		}
	}

	p := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER)
	args := p.BuildLaunchArgs("server.jar", profile.LaunchInput{
		Memory:     2048,
		ServerArgs: []string{"--plugins", "../victim/plugins", "--online-mode", "false", "--forceUpgrade", "--nogui"},
	})
	if !slices.Contains(args, "--forceUpgrade") || !slices.Contains(args, "--nogui") {
		t.Fatalf("expected safe server args retained in %v", args)
	}
	for _, banned := range []string{"--plugins", "../victim/plugins", "--online-mode", "false"} {
		if slices.Contains(args, banned) {
			t.Fatalf("unsafe server arg %q leaked into launch args %v", banned, args)
		}
	}
}

func TestValidateProcessEnvironment(t *testing.T) {
	if err := profile.ValidateProcessEnvironment(map[string]string{"MINECRAFT_EULA": "true", "CUSTOM_KEY": "ok"}); err != nil {
		t.Fatalf("safe env rejected: %v", err)
	}
	for _, badKey := range []string{
		"LD_PRELOAD",
		"DYLD_INSERT_LIBRARIES",
		"JAVA_TOOL_OPTIONS",
		"OPENSSL_CONF",
		"OPENSSL_MODULES",
		"OPENSSL_ENGINES",
		"SSL_CERT_FILE",
		"SSL_CERT_DIR",
		"HTTP_PROXY",
		"HTTPS_PROXY",
		"ALL_PROXY",
		"NO_PROXY",
		"GLIBC_TUNABLES",
		"HOSTALIASES",
	} {
		if err := profile.ValidateProcessEnvironment(map[string]string{badKey: "http://127.0.0.1:8080"}); err == nil {
			t.Errorf("ValidateProcessEnvironment allowed dangerous key %q", badKey)
		}
	}
	if err := profile.ValidateProcessEnvironment(map[string]string{"BIG": strings.Repeat("x", 8192)}); err == nil {
		t.Fatal("ValidateProcessEnvironment allowed 8192-byte value")
	}
}
