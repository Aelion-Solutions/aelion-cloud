package servers

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	maxJvmArgsCount    = 64
	maxJvmArgLength    = 256
	maxServerArgsCount = 16
	maxServerArgLength = 64
	maxEnvVarCount     = 128
	maxEnvKeyLength    = 128
)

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

var allowedJavaNamespaceProps = map[string]struct{}{
	"java.awt.headless":            {},
	"java.net.preferipv4stack":     {},
	"java.net.preferipv6addresses": {},
}

var allowedUserNamespaceProps = map[string]struct{}{
	"user.timezone": {},
	"user.language": {},
	"user.country":  {},
	"user.region":   {},
}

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
	jvmSafeCharsRE   = regexp.MustCompile(`^[A-Za-z0-9._:=+/,-]+$`)
	xxNumericValRE   = regexp.MustCompile(`^[0-9]+([.][0-9]+)?[kKmMgG]?$`)
	propKeyRE        = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9._-]{0,63}$`)
	addModulesValRE  = regexp.MustCompile(`^[A-Za-z0-9._]+(,[A-Za-z0-9._]+)*$`)
	addOpensValRE    = regexp.MustCompile(`^[A-Za-z0-9._]+/[A-Za-z0-9._]+=(ALL-UNNAMED|[A-Za-z0-9._,]+)$`)
	unsafeJavaPathRE = regexp.MustCompile(`[;|&$` + "`" + `<>(){}*?!~'"\\\n\r\x00-\x1f\x7f]`)
	windowsAbsPathRE = regexp.MustCompile(`^[A-Za-z]:/`)
)

// trustedJavaPrefixes are standard OS-managed JVM installation directories.
var trustedJavaPrefixes = []string{
	"/usr/bin/",
	"/usr/local/bin/",
	"/usr/lib/jvm/",
	"/usr/lib64/jvm/",
	"/etc/alternatives/",
	"/opt/java/",
	"/opt/jdk",
	"/opt/jvm/",
	"/opt/temurin",
	"/opt/corretto",
	"/opt/zulu",
	"/opt/graalvm",
	"/opt/homebrew/",
	"/snap/",
	"/nix/store/",
	"/library/java/",
	"/system/library/frameworks/javavm.framework/",
	"c:/program files/java/",
	"c:/program files/eclipse adoptium/",
	"c:/program files/adoptopenjdk/",
	"c:/program files/microsoft/",
	"c:/program files/zulu/",
	"c:/program files/amazon corretto/",
	"c:/program files/bellsoft/",
	"c:/program files/semeru/",
	"c:/program files/sapmachine/",
	"c:/program files/graalvm/",
	"c:/program files/openjdk/",
	"c:/program files (x86)/java/",
}

var blockedProcessEnvKeys = map[string]struct{}{
	"LD_PRELOAD":                {},
	"LD_LIBRARY_PATH":           {},
	"LD_AUDIT":                  {},
	"LD_DEBUG":                  {},
	"DYLD_INSERT_LIBRARIES":     {},
	"DYLD_LIBRARY_PATH":         {},
	"DYLD_FORCE_FLAT_NAMESPACE": {},
	"PATH":                      {},
	"PATHEXT":                   {},
	"COMSPEC":                   {},
	"SYSTEMROOT":                {},
	"WINDIR":                    {},
	"SHELL":                     {},
	"BASH_ENV":                  {},
	"ENV":                       {},
	"GCONV_PATH":                {},
	"IFS":                       {},
	"CDPATH":                    {},
	"PROMPT_COMMAND":            {},
	"ZDOTDIR":                   {},
	"PYTHONPATH":                {},
	"PERL5OPT":                  {},
	"RUBYOPT":                   {},
	"NODE_OPTIONS":              {},
	"JAVA_TOOL_OPTIONS":         {},
	"_JAVA_OPTIONS":             {},
	"JDK_JAVA_OPTIONS":          {},
	"IBM_JAVA_OPTIONS":          {},
	"OPENJ9_JAVA_OPTIONS":       {},
	"JAVA_OPTS":                 {},
	"CLASSPATH":                 {},
	"JAVA_HOME":                 {},
	"HOME":                      {},
	"TMPDIR":                    {},
	"TEMP":                      {},
	"TMP":                       {},
	"AELION_SERVER_ID":          {},
	"AELION_SERVER_NAME":        {},
}

// normalizeLegacyUpdateJvmArgs strips the exact legacy default "-Xms512M" from
// an update payload ONLY when the existing server record already persisted it,
// so operators editing pre-hardening servers in the UI can save cleanly while
// migrating off the redundant heap flag (daemon manages -Xms/-Xmx automatically).
// All other -Xms*, -Xmx*, and unsafe flags remain untouched and are rejected.
func normalizeLegacyUpdateJvmArgs(existingArgs, incomingArgs []string) []string {
	hadLegacyXms := false
	for _, a := range existingArgs {
		if strings.EqualFold(a, "-xms512m") {
			hadLegacyXms = true
			break
		}
	}
	if !hadLegacyXms {
		return incomingArgs
	}
	out := make([]string, 0, len(incomingArgs))
	for _, a := range incomingArgs {
		if strings.EqualFold(a, "-xms512m") {
			continue
		}
		out = append(out, a)
	}
	return out
}

// ValidateJvmArgs validates every JVM argument against the strict allow-list.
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

// ValidateServerArgs validates every post-JAR server argument against the strict
// allow-list so server flags cannot override plugins/world/config paths, bind
// ports, or online-mode guards.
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

// ValidateServerArg validates a single post-JAR Minecraft/proxy server CLI flag.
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

// ValidateJavaPath restricts javaPath to bare "java"/"java.exe", the panel's
// configured defaultJavaPath, or a validated absolute Java executable under
// standard OS JVM installation directories.
func ValidateJavaPath(javaPath, configuredDefault string) error {
	if unsafeJavaPathRE.MatchString(javaPath) {
		return fmt.Errorf("unsafe javaPath rejected")
	}
	p := strings.TrimSpace(javaPath)
	if p == "" || len(p) > 512 {
		return fmt.Errorf("invalid javaPath")
	}
	if strings.Contains(p, "..") {
		return fmt.Errorf("unsafe javaPath rejected")
	}
	lower := strings.ToLower(p)
	if lower == "java" || lower == "java.exe" {
		return nil
	}
	if !strings.HasPrefix(p, "/") && !windowsAbsPathRE.MatchString(p) {
		return fmt.Errorf("javaPath must be 'java' or an absolute path")
	}
	base := strings.ToLower(filepath.Base(p))
	if base != "java" && base != "java.exe" {
		return fmt.Errorf("javaPath must reference a java binary")
	}
	if def := strings.TrimSpace(configuredDefault); def != "" && strings.EqualFold(filepath.ToSlash(def), filepath.ToSlash(p)) {
		return nil
	}
	norm := strings.ToLower(filepath.ToSlash(p))
	if norm == "/opt/java" {
		return nil
	}
	for _, prefix := range trustedJavaPrefixes {
		if strings.HasPrefix(norm, prefix) {
			return nil
		}
	}
	return fmt.Errorf("javaPath %q is not in an allowed JVM installation directory", p)
}

// ValidateProcessEnvironment rejects dangerous loader/JVM/shell environment keys.
func ValidateProcessEnvironment(env map[string]string) error {
	if len(env) > maxEnvVarCount {
		return fmt.Errorf("too many environment variables (max %d)", maxEnvVarCount)
	}
	for k, v := range env {
		if k == "" || len(k) > maxEnvKeyLength || strings.ContainsAny(k, "=\x00\r\n") {
			return fmt.Errorf("invalid environment variable name %q", k)
		}
		if strings.ContainsRune(v, '\x00') {
			return fmt.Errorf("invalid null byte in environment variable %q", k)
		}
		upper := strings.ToUpper(k)
		if _, blocked := blockedProcessEnvKeys[upper]; blocked {
			return fmt.Errorf("environment variable %q is not allowed", k)
		}
		if strings.HasPrefix(upper, "LD_") ||
			strings.HasPrefix(upper, "DYLD_") ||
			strings.HasPrefix(upper, "AELION_") ||
			strings.HasPrefix(upper, "_JAVA_") ||
			strings.HasPrefix(upper, "JAVA_TOOL_") ||
			strings.HasPrefix(upper, "JDK_JAVA_") {
			return fmt.Errorf("environment variable %q is not allowed", k)
		}
	}
	return nil
}
