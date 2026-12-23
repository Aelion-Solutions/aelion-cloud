package strutil

import "strings"

// ToValidUTF8 replaces invalid UTF-8 byte sequences so protobuf string fields
// can be marshaled. Minecraft/JVM console output on Windows often contains
// legacy code-page bytes or binary noise that would otherwise abort the RPC
// session with "string field contains invalid UTF-8".
func ToValidUTF8(s string) string {
	return strings.ToValidUTF8(s, "\uFFFD")
}
