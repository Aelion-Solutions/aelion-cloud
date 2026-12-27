package profile

import (
	"fmt"
	"regexp"
	"strings"
)

const (
	maxJvmArgsCount    = 64
	maxJvmArgLength    = 256
	maxServerArgsCount = 16
	maxServerArgLength = 64
)

// blockedJvmArgPrefixes lists case-insensitive prefixes that enable host RCE,
// arbitrary file read/write, classloader/agent injection, or RAM quota bypass.
var blockedJvmArgPrefixes = []string{
	"-xmx",
	"-xms",
	"-xx:maxheapsize",
	"-xx:initialheapsize",
	"-xx:minheapsize",
	"-xx:maxram",
	"-xx:maxrampercentage",
	"-xx:initialrampercentage",
	"-xx:minrampercentage",
	"-xx:onoutofmemoryerror",
	"-xx:onerror",
	"-xx:errorfile",
	"-xx:heapdumppath",
	"-xx:startflightrecording",
	"-xx:flightrecorderoptions",
	"-xx:flagsfile",
	"-xx:sharedarchivefile",
	"-xx:archiveclassesatexit",
	"-xx:logfilename",
	"-xx:compilecommand",
	"-xx:replaydatafile",
	"-xx:nativedump",
	"-xx:perfdatalog",
	"-xx:unlockdiagnosticvmoptions",
	"-javaagent",
	"-agentlib",
	"-agentpath",
	"-xrun",
	"-xbootclasspath",
	"-xpatch",
	"-xlog",
	"--patch-module",
	"--upgrade-module-path",
	"--module-path",
	"--class-path",
	"-classpath",
	"-cp",
	"-djava.security.",
	"-djavax.net.",
	"-djavax.script.",
	"-dio.netty.native.",
	"-dorg.sqlite.lib.",
	"-dlibrary.jansi.",
	"-dorg.lwjgl.library",
	"-dorg.apache.commons.logging.",
	"-dhttp.proxy",
	"-dhttps.proxy",
	"-dsocksproxy",
	"-dftp.proxy",
	"-djava.net.usesystemproxies",
	"-djava.library.path",
	"-djava.ext.dirs",
	"-djava.endorsed.dirs",
	"-djava.class.path",
	"-djava.system.class.loader",
	"-djava.rmi.",
	"-djava.io.tmpdir",
	"-djava.home",
	"-djava.util.logging.",
	"-duser.dir",
	"-duser.home",
}

// allowedXXBooleans is the strict allow-list of safe -XX:+Flag / -XX:-Flag options
// covering Aikar's G1GC flags, ZGC, Shenandoah, Parallel/Serial GC, and Paper/Velocity tuning.
var allowedXXBooleans = map[string]struct{}{
	"UseG1GC":                        {},
	"UseZGC":                         {},
	"ZGenerational":                  {},
	"ZUncommit":                      {},
	"ZProactive":                     {},
	"UseShenandoahGC":                {},
	"ShenandoahUncommit":             {},
	"UseParallelGC":                  {},
	"UseSerialGC":                    {},
	"ParallelRefProcEnabled":         {},
	"UnlockExperimentalVMOptions":    {},
	"DisableExplicitGC":              {},
	"AlwaysPreTouch":                 {},
	"PerfDisableSharedMem":           {},
	"UseNUMA":                        {},
	"UseLargePages":                  {},
	"UseTransparentHugePages":        {},
	"UseStringDeduplication":         {},
	"UseCompressedOops":              {},
	"UseCompressedClassPointers":     {},
	"UseFastUnorderedTimeStamps":     {},
	"UseAES":                         {},
	"UseAESIntrinsics":               {},
	"UseFMA":                         {},
	"UseVectorCmov":                  {},
	"UseSIMDForMemoryOperations":     {},
	"UseFastJNIAccessors":            {},
	"OmitStackTraceInFastThrow":      {},
	"TieredCompilation":              {},
	"UseBiasedLocking":               {},
	"UseAdaptiveSizePolicy":          {},
	"ExplicitGCInvokesConcurrent":    {},
	"G1UseAdaptiveIHOP":              {},
	"G1EagerReclaimHumongousObjects": {},
	"G1EagerReclaimHumongousObjectsWithStaleRefs": {},
	"AlwaysActAsServerClassMachine":               {},
	"UseCriticalJavaThreadPriority":               {},
	"SegmentedCodeCache":                          {},
	"ExitOnOutOfMemoryError":                      {},
	"CrashOnOutOfMemoryError":                     {},
}

// allowedXXNumericKeys is the strict allow-list of safe -XX:Key=<num>[unit] GC/JIT tuning keys.
var allowedXXNumericKeys = map[string]struct{}{
	"MaxGCPauseMillis":                {},
	"GCPauseIntervalMillis":           {},
	"G1NewSizePercent":                {},
	"G1MaxNewSizePercent":             {},
	"G1HeapRegionSize":                {},
	"G1ReservePercent":                {},
	"G1HeapWastePercent":              {},
	"G1MixedGCCountTarget":            {},
	"G1MixedGCLiveThresholdPercent":   {},
	"G1RSetUpdatingPauseTimePercent":  {},
	"G1ConcRefinementThreads":         {},
	"G1PeriodicGCInterval":            {},
	"G1PeriodicGCSystemLoadThreshold": {},
	"InitiatingHeapOccupancyPercent":  {},
	"SurvivorRatio":                   {},
	"MaxTenuringThreshold":            {},
	"NewRatio":                        {},
	"TargetSurvivorRatio":             {},
	"ParallelGCThreads":               {},
	"ConcGCThreads":                   {},
	"ActiveProcessorCount":            {},
	"ReservedCodeCacheSize":           {},
	"InitialCodeCacheSize":            {},
	"NonNMethodCodeHeapSize":          {},
	"ProfiledCodeHeapSize":            {},
	"NonProfiledCodeHeapSize":         {},
	"CICompilerCount":                 {},
	"CompileThreshold":                {},
	"InlineSmallCode":                 {},
	"MaxInlineLevel":                  {},
	"FreqInlineSize":                  {},
	"MaxInlineSize":                   {},
	"NmethodSweepActivity":            {},
	"AllocatePrefetchStyle":           {},
	"GuaranteedSafepointInterval":     {},
	"ZAllocationSpikeTolerance":       {},
	"ZCollectionInterval":             {},
	"ZUncommitDelay":                  {},
	"ZMarkStackSpaceLimit":            {},
	"ShenandoahUncommitDelay":         {},
	"ShenandoahGuaranteedGCInterval":  {},
	"ShenandoahGarbageThreshold":      {},
	"ShenandoahMinFreeThreshold":      {},
	"ShenandoahFreeThreshold":         {},
}

var allowedXXEnumValues = map[string]map[string]struct{}{
	"ShenandoahGCMode": {
		"satb":    {},
		"iu":      {},
		"passive": {},
	},
	"ShenandoahGCHeuristics": {
		"adaptive":   {},
		"static":     {},
		"compact":    {},
		"aggressive": {},
	},
}

// allowedJavaNamespaceProps are the only -Djava.* properties permitted.
var allowedJavaNamespaceProps = map[string]struct{}{
	"java.awt.headless":            {},
	"java.net.preferipv4stack":     {},
	"java.net.preferipv6addresses": {},
}

// allowedUserNamespaceProps are the only -Duser.* properties permitted.
var allowedUserNamespaceProps = map[string]struct{}{
	"user.timezone": {},
	"user.language": {},
	"user.country":  {},
	"user.region":   {},
}

// blockedPropPrefixes are dangerous JVM/JDK/network/native/logging-config namespaces.
var blockedPropPrefixes = []string{
	"javax.",
	"javax.script.",
	"com.sun.",
	"sun.",
	"jdk.",
	"http.",
	"https.",
	"ftp.",
	"socks",
	"jna.",
	"awt.",
	"io.netty.native.",
	"org.sqlite.lib.",
	"library.jansi.",
	"org.lwjgl.library",
	"org.apache.commons.logging.",
	"org.apache.logging.",
	"org.xml.",
	"org.omg.",
	"org.w3c.",
	"org.ietf.",
	"org.jcp.",
	"polyglot.",
	"graal.",
	"truffle.",
	"nashorn.",
	"rhino.",
	"jndi.",
	"rmi.",
	"ssl.",
	"tls.",
	"security.",
}

// blockedPropSubstrings catch dangerous config/loader properties even in third-party namespaces.
var blockedPropSubstrings = []string{
	"configurationfile",
	"configfile",
	"truststore",
	"keystore",
	"classpath",
	"library.path",
	"librarypath",
	"lib.path",
	"lib.name",
	"native.workdir",
	"logfactory",
	"class.loader",
}

// allowedServerArgs is the strict allow-list of safe boolean CLI flags accepted
// after `-jar <startupJar>`. Value/path/network flags (--plugins, -P, --config,
// --world-dir, --port, --host, --online-mode, etc.) are always rejected.
var allowedServerArgs = map[string]struct{}{
	"nogui":                 {},
	"--nogui":               {},
	"--noconsole":           {},
	"--nojline":             {},
	"--forceupgrade":        {},
	"--erasecache":          {},
	"--safemode":            {},
	"--bonuschest":          {},
	"--demo":                {},
	"--recreateregionfiles": {},
	"--initsettings":        {},
}

var (
	jvmSafeCharsRE  = regexp.MustCompile(`^[A-Za-z0-9._:=+/,-]+$`)
	xxNumericValRE  = regexp.MustCompile(`^[0-9]+([.][0-9]+)?[kKmMgG]?$`)
	propKeyRE       = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9._-]{0,63}$`)
	addModulesValRE = regexp.MustCompile(`^[A-Za-z0-9._]+(,[A-Za-z0-9._]+)*$`)
	addOpensValRE   = regexp.MustCompile(`^[A-Za-z0-9._]+/[A-Za-z0-9._]+=(ALL-UNNAMED|[A-Za-z0-9._,]+)$`)
)

// ValidateJvmArgs verifies every JVM argument in args against the strict allow-list.
func ValidateJvmArgs(args []string) error {
	if len(args) > maxJvmArgsCount {
		return fmt.Errorf("too many JVM arguments (max %d)", maxJvmArgsCount)
	}
	for _, arg := range args {
		if err := ValidateJvmArg(arg); err != nil {
			return err
		}
	}
	return nil
}

// ValidateServerArgs verifies every post-JAR server argument against the strict
// allow-list so server flags cannot escape the server directory or override
// network/auth controls.
func ValidateServerArgs(args []string) error {
	if len(args) > maxServerArgsCount {
		return fmt.Errorf("too many server arguments (max %d)", maxServerArgsCount)
	}
	for _, arg := range args {
		if err := ValidateServerArg(arg); err != nil {
			return err
		}
	}
	return nil
}

// ValidateServerArg validates a single post-JAR server argument.
func ValidateServerArg(arg string) error {
	if arg == "" || len(arg) > maxServerArgLength {
		return fmt.Errorf("invalid server argument length")
	}
	if strings.ContainsAny(arg, " \t\r\n\x00/\\=") || strings.Contains(arg, "..") {
		return fmt.Errorf("server argument %q is not allowed", arg)
	}
	if _, ok := allowedServerArgs[strings.ToLower(arg)]; !ok {
		return fmt.Errorf("server argument %q is not permitted", arg)
	}
	return nil
}

// ValidateJvmArg validates a single JVM argument against the strict allow-list
// and explicit RCE / quota-bypass deny-list.
func ValidateJvmArg(arg string) error {
	if arg == "" || len(arg) > maxJvmArgLength {
		return fmt.Errorf("invalid JVM argument length")
	}
	if strings.HasPrefix(arg, "@") {
		return fmt.Errorf("JVM argfile %q is not allowed", arg)
	}
	if !jvmSafeCharsRE.MatchString(arg) {
		return fmt.Errorf("JVM argument %q contains disallowed characters", arg)
	}
	if !strings.HasPrefix(arg, "-") {
		return fmt.Errorf("JVM argument %q must start with '-'", arg)
	}

	lower := strings.ToLower(arg)
	for _, blocked := range blockedJvmArgPrefixes {
		if strings.HasPrefix(lower, blocked) {
			return fmt.Errorf("JVM argument %q is not allowed", arg)
		}
	}

	if arg == "-server" {
		return nil
	}
	if strings.HasPrefix(arg, "-XX:") {
		return validateXXFlag(arg)
	}
	if strings.HasPrefix(arg, "-D") {
		return validateSystemProperty(arg)
	}
	if strings.HasPrefix(arg, "--add-modules=") {
		val := strings.TrimPrefix(arg, "--add-modules=")
		if !addModulesValRE.MatchString(val) {
			return fmt.Errorf("invalid --add-modules value in %q", arg)
		}
		return nil
	}
	if strings.HasPrefix(arg, "--add-opens=") {
		val := strings.TrimPrefix(arg, "--add-opens=")
		if !addOpensValRE.MatchString(val) {
			return fmt.Errorf("invalid --add-opens value in %q", arg)
		}
		return nil
	}
	if strings.HasPrefix(arg, "--add-exports=") {
		val := strings.TrimPrefix(arg, "--add-exports=")
		if !addOpensValRE.MatchString(val) {
			return fmt.Errorf("invalid --add-exports value in %q", arg)
		}
		return nil
	}
	if arg == "--enable-native-access=ALL-UNNAMED" {
		return nil
	}

	return fmt.Errorf("JVM argument %q is not permitted", arg)
}

func validateXXFlag(arg string) error {
	body := strings.TrimPrefix(arg, "-XX:")
	if body == "" {
		return fmt.Errorf("empty -XX flag")
	}
	if body[0] == '+' || body[0] == '-' {
		flagName := body[1:]
		if _, ok := allowedXXBooleans[flagName]; !ok {
			return fmt.Errorf("JVM flag %q is not allowed", arg)
		}
		return nil
	}
	key, val, ok := strings.Cut(body, "=")
	if !ok || key == "" || val == "" {
		return fmt.Errorf("JVM flag %q is not allowed", arg)
	}
	if _, ok := allowedXXNumericKeys[key]; ok {
		if !xxNumericValRE.MatchString(val) {
			return fmt.Errorf("JVM flag %q has invalid numeric value", arg)
		}
		return nil
	}
	if allowedVals, ok := allowedXXEnumValues[key]; ok {
		if _, valid := allowedVals[val]; valid {
			return nil
		}
		return fmt.Errorf("JVM flag %q has invalid enum value", arg)
	}
	return fmt.Errorf("JVM flag %q is not allowed", arg)
}

func validateSystemProperty(arg string) error {
	body := strings.TrimPrefix(arg, "-D")
	key, val, hasVal := strings.Cut(body, "=")
	if !propKeyRE.MatchString(key) {
		return fmt.Errorf("invalid JVM system property %q", arg)
	}
	if hasVal && (strings.Contains(val, "..") || len(val) > 160) {
		return fmt.Errorf("invalid JVM system property value in %q", arg)
	}
	lowerKey := strings.ToLower(key)
	if strings.HasPrefix(lowerKey, "java.") {
		if _, ok := allowedJavaNamespaceProps[lowerKey]; !ok {
			return fmt.Errorf("JVM system property %q is not allowed", arg)
		}
		return nil
	}
	if strings.HasPrefix(lowerKey, "user.") {
		if _, ok := allowedUserNamespaceProps[lowerKey]; !ok {
			return fmt.Errorf("JVM system property %q is not allowed", arg)
		}
		return nil
	}
	for _, prefix := range blockedPropPrefixes {
		if strings.HasPrefix(lowerKey, prefix) {
			return fmt.Errorf("JVM system property %q is not allowed", arg)
		}
	}
	for _, sub := range blockedPropSubstrings {
		if strings.Contains(lowerKey, sub) {
			return fmt.Errorf("JVM system property %q is not allowed", arg)
		}
	}
	if strings.HasPrefix(lowerKey, "log4j") || strings.HasPrefix(lowerKey, "logback") {
		switch lowerKey {
		case "log4j2.formatmsgnolookups", "log4j2.asyncqueuefullpolicy", "log4j.skipjansi":
			return nil
		default:
			return fmt.Errorf("JVM system property %q is not allowed", arg)
		}
	}
	return nil
}
