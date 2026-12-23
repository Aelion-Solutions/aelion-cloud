package profile

import cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"

var javaDedicated = &Profile{
	Software:      cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
	Kind:          KindJavaDedicated,
	PrimaryConfig: "server.properties",
	RequiresEula:  true,
	AppendNogui:   true,
	ReadyPatterns: compilePatterns(`(?i)Done \([\d.]+s\)!.*(For help|type "help")`),
	StopCommand:   "stop",
	PlayerCount:   PlayerCountSLP,
}

var velocity = &Profile{
	Software:      cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY,
	Kind:          KindProxy,
	PrimaryConfig: "velocity.toml",
	RequiresEula:  false,
	AppendNogui:   false,
	ReadyPatterns: compilePatterns(`(?i)Done \([\d.]+s\)!`, `(?i)Listening on`),
	StopCommand:   "shutdown",
	PlayerCount:   PlayerCountSLP,
}

var bungeecord = &Profile{
	Software:      cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD,
	Kind:          KindProxy,
	PrimaryConfig: "config.yml",
	RequiresEula:  false,
	AppendNogui:   false,
	ReadyPatterns: compilePatterns(`(?i)Listening on`),
	StopCommand:   "end",
	PlayerCount:   PlayerCountSLP,
}

// ForSoftware returns the profile for a server software enum.
func ForSoftware(sw cloudv2.ServerSoftware) *Profile {
	switch sw {
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY:
		return velocity
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD:
		return bungeecord
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
		cloudv2.ServerSoftware_SERVER_SOFTWARE_VANILLA,
		cloudv2.ServerSoftware_SERVER_SOFTWARE_FORGE,
		cloudv2.ServerSoftware_SERVER_SOFTWARE_FABRIC,
		cloudv2.ServerSoftware_SERVER_SOFTWARE_CUSTOM:
		return javaDedicated
	default:
		return javaDedicated
	}
}

// IsProxySoftware reports whether the software is a proxy stack.
func IsProxySoftware(sw cloudv2.ServerSoftware) bool {
	return ForSoftware(sw).Kind == KindProxy
}
