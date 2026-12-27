package servers

import (
	"strings"
	"testing"
)

func TestValidateJvmArgs_AllowsRealWorldMinecraftFlags(t *testing.T) {
	t.Parallel()
	valid := []string{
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
		"-Dpaper.playerconnection.keepalive=60",
		"-Dcom.mojang.eula.agree=true",
		"--add-modules=jdk.incubator.vector",
		"--add-opens=java.base/java.lang=ALL-UNNAMED",
		"--add-exports=java.base/sun.nio.ch=ALL-UNNAMED",
	}
	if err := ValidateJvmArgs(valid); err != nil {
		t.Fatalf("expected valid Minecraft JVM flags allowed, got error: %v", err)
	}
}

func TestValidateJvmArg_BlocksDangerousFlags(t *testing.T) {
	t.Parallel()
	blocked := []string{
		"-Xmx8G",
		"-Xms512M",
		"-XX:MaxHeapSize=8G",
		"-XX:OnOutOfMemoryError=/bin/sh",
		"-XX:OnError=id",
		"-XX:ErrorFile=/tmp/err",
		"-XX:HeapDumpPath=/tmp/dump",
		"-XX:StartFlightRecording=filename=/tmp/f.jfr",
		"-XX:FlightRecorderOptions=repository=/tmp",
		"-XX:FlagsFile=/etc/passwd",
		"-XX:SharedArchiveFile=/tmp/s.jsa",
		"-javaagent:/tmp/evil.jar",
		"-agentlib:jdwp=transport=dt_socket,server=y,suspend=n,address=5005",
		"-agentpath:/tmp/evil.so",
		"-Xbootclasspath/a:/tmp/x.jar",
		"-Xpatch:java.base=/tmp/x",
		"@/etc/passwd",
		"-Djava.security.policy=/tmp/all.policy",
		"-Djavax.net.ssl.trustStore=/tmp/t.jks",
		"-Dhttp.proxyHost=127.0.0.1",
		"-Dhttps.proxyHost=127.0.0.1",
		"-DsocksProxyHost=127.0.0.1",
		"-Djava.library.path=/tmp",
		"-Djavax.script.engine=evil",
		"-Dio.netty.native.workdir=/tmp/evil",
		"-Dorg.sqlite.lib.path=/tmp/evil",
		"-Dorg.sqlite.lib.name=evil.so",
		"-Dlibrary.jansi.path=/tmp/evil",
		"-Dlibrary.jansi.name=evil.so",
		"-Dorg.lwjgl.librarypath=/tmp/evil",
		"-Dorg.apache.commons.logging.LogFactory=com.evil.Factory",
		"-Dminecraft.api.env=custom",
		"-Dminecraft.api.session.host=http://127.0.0.1:8080",
		"-Dminecraft.api.auth.host=https://attacker.example",
		"-Dmojang.auth.host=https://attacker.example",
		"-Dlog4j2.formatMsgNoLookups=false",
		"-Dlog4j2.formatMsgNoLookups=true",
		"-Dorg.apache.logging.log4j.simplelog.StatusLogger.level=TRACE",
		"-Dio.netty.maxDirectMemory=999999999999",
		"-Dio.netty.eventLoopThreads=99999",
		"-Dorg.sqlite.tmpdir=/tmp",
		"-Djdk.internal.misc.Unsafe=true",
		"-Dcustom.endpoint=http://169.254.169.254/latest/meta-data",
		"-Dcustom.https=https://evil.example/payload",
		"-XX:ReservedCodeCacheSize=100G",
		"-XX:InitialCodeCacheSize=1G",
		"-XX:NonNMethodCodeHeapSize=512M",
		"-XX:G1HeapRegionSize=64M",
		"-XX:ParallelGCThreads=99999",
		"-XX:ParallelGCThreads=1k",
		"-XX:ConcGCThreads=33",
		"-XX:CICompilerCount=64",
		"-XX:MaxGCPauseMillis=0",
		"-XX:MaxGCPauseMillis=10001",
		"-XX:+UseG1GC;id",
		"-XX:+UseG1GC\n-Xmx16G",
		"-XX:+UseG1GC\x00",
	}
	for _, flag := range blocked {
		if err := ValidateJvmArg(flag); err == nil {
			t.Errorf("ValidateJvmArg(%q) = nil, want rejection", flag)
		}
	}
}

func TestValidateServerArgs(t *testing.T) {
	t.Parallel()
	allowed := []string{
		"nogui",
		"--nogui",
		"--noconsole",
		"--nojline",
		"--forceUpgrade",
		"--eraseCache",
		"--safeMode",
	}
	if err := ValidateServerArgs(allowed); err != nil {
		t.Fatalf("expected standard safe server args allowed, got %v", err)
	}

	blocked := []string{
		"",
		"--plugins",
		"-P",
		"--plugins=../victim/plugins",
		"-P=/tmp",
		"--config",
		"-c",
		"--world-dir",
		"-W",
		"--bukkit-settings",
		"--spigot-settings",
		"--paper-settings",
		"--universe",
		"--port",
		"-p",
		"--host",
		"-h",
		"--online-mode",
		"-o",
		"../escape",
		"/etc/passwd",
		"nogui --port 25565",
	}
	for _, arg := range blocked {
		if err := ValidateServerArg(arg); err == nil {
			t.Errorf("ValidateServerArg(%q) = nil, want rejection", arg)
		}
	}
}

func TestValidateJavaPath(t *testing.T) {
	t.Parallel()
	allowed := []string{
		"java",
		"java.exe",
		"/usr/bin/java",
		"/usr/lib/jvm/java-21-openjdk/bin/java",
		"/opt/java/openjdk/bin/java",
		"C:/Program Files/Java/jdk-21/bin/java.exe",
	}
	for _, p := range allowed {
		if err := ValidateJavaPath(p, ""); err != nil {
			t.Errorf("ValidateJavaPath(%q) unexpected error: %v", p, err)
		}
	}

	blocked := []string{
		"",
		"/bin/sh",
		"/bin/bash",
		"/usr/bin/python3",
		"/tmp/java",
		"/var/lib/aelion/servers/srv-1/java",
		"./java",
		"../bin/java",
		"/usr/bin/java;id",
		"/usr/bin/java\n",
	}
	for _, p := range blocked {
		if err := ValidateJavaPath(p, ""); err == nil {
			t.Errorf("ValidateJavaPath(%q) = nil, want rejection", p)
		}
	}

	// Admin-configured defaultJavaPath is explicitly permitted.
	if err := ValidateJavaPath("/custom/jdk21/bin/java", "/custom/jdk21/bin/java"); err != nil {
		t.Fatalf("expected configured defaultJavaPath allowed: %v", err)
	}
}

func TestValidateProcessEnvironment(t *testing.T) {
	t.Parallel()
	if err := ValidateProcessEnvironment(map[string]string{"MINECRAFT_EULA": "true", "SERVER_PORT": "25565"}); err != nil {
		t.Fatalf("safe env rejected: %v", err)
	}
	for _, badKey := range []string{
		"LD_PRELOAD",
		"DYLD_INSERT_LIBRARIES",
		"JAVA_TOOL_OPTIONS",
		"_JAVA_OPTIONS",
		"JDK_JAVA_OPTIONS",
		"IBM_JAVA_OPTIONS",
		"OPENJ9_JAVA_OPTIONS",
		"BASH_ENV",
		"ENV",
		"GCONV_PATH",
		"PATH",
		"COMSPEC",
		"AELION_AERO_TOKEN",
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
		"BAD=KEY",
		"BAD\nKEY",
	} {
		if err := ValidateProcessEnvironment(map[string]string{badKey: "val"}); err == nil {
			t.Errorf("ValidateProcessEnvironment allowed dangerous key %q", badKey)
		}
	}
	if err := ValidateProcessEnvironment(map[string]string{"CUSTOM_BIG": strings.Repeat("a", 8192)}); err == nil {
		t.Fatal("ValidateProcessEnvironment allowed 8192-byte env value")
	}
}
