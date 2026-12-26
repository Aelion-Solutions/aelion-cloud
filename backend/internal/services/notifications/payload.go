package notifications

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ChannelType identifies a notification delivery target format.
type ChannelType string

const (
	ChannelDiscord ChannelType = "discord"
	ChannelSlack   ChannelType = "slack"
	ChannelWebhook ChannelType = "webhook"
)

// Severity classifies alert urgency.
type Severity string

const (
	SeverityInfo     Severity = "info"
	SeverityWarning  Severity = "warning"
	SeverityCritical Severity = "critical"
)

// Canonical domain event names emitted by the alerting engine.
const (
	EventNodeOffline           = "node.offline"
	EventNodeOnline            = "node.online"
	EventNodeResourceThreshold = "node.resource_threshold"
	EventServerCrashed         = "server.crashed"
	EventServerCrashLoopOpen   = "server.crash_loop_open"
	EventGroupCapacityDegraded = "group.capacity_degraded"
	EventGroupHealCircuitOpen  = "group.heal_circuit_open"
	EventGroupRolloutCompleted = "group.rollout_completed"
	EventGroupRolloutFailed    = "group.rollout_failed"
	EventBackupFailed          = "backup.failed"
	EventBackupOffsiteFailed   = "backup.offsite_failed"
	EventPluginUpdateAvailable = "plugin.update_available"
	EventSystemUpdateAvailable = "system.update_available"
	EventScheduleFailed        = "schedule.failed"
	EventTestPing              = "test.ping"
)

var knownEventTypes = map[string]struct{}{
	"*":                        {},
	EventNodeOffline:           {},
	EventNodeOnline:            {},
	EventNodeResourceThreshold: {},
	EventServerCrashed:         {},
	EventServerCrashLoopOpen:   {},
	EventGroupCapacityDegraded: {},
	EventGroupHealCircuitOpen:  {},
	EventGroupRolloutCompleted: {},
	EventGroupRolloutFailed:    {},
	EventBackupFailed:          {},
	EventBackupOffsiteFailed:   {},
	EventPluginUpdateAvailable: {},
	EventSystemUpdateAvailable: {},
	EventScheduleFailed:        {},
}

// Event describes an alertable condition dispatched through notification channels.
type Event struct {
	Type         string         `json:"event"`
	Severity     Severity       `json:"severity"`
	Title        string         `json:"title"`
	Message      string         `json:"message"`
	ResourceType string         `json:"resourceType,omitempty"`
	ResourceID   string         `json:"resourceId,omitempty"`
	Metadata     map[string]any `json:"metadata,omitempty"`
	Timestamp    time.Time      `json:"timestamp"`
}

// IsValidChannelType checks if t is one of discord, slack, or webhook.
func IsValidChannelType(t string) bool {
	switch ChannelType(strings.ToLower(strings.TrimSpace(t))) {
	case ChannelDiscord, ChannelSlack, ChannelWebhook:
		return true
	default:
		return false
	}
}

// IsValidSeverity checks if s is one of info, warning, or critical.
func IsValidSeverity(s string) bool {
	switch Severity(strings.ToLower(strings.TrimSpace(s))) {
	case SeverityInfo, SeverityWarning, SeverityCritical:
		return true
	default:
		return false
	}
}

// SeverityRank returns an ordered integer for severity threshold comparison.
func SeverityRank(s Severity) int {
	switch Severity(strings.ToLower(strings.TrimSpace(string(s)))) {
	case SeverityCritical:
		return 3
	case SeverityWarning:
		return 2
	default:
		return 1
	}
}

// IsValidEventType reports whether eventType is a supported subscription token.
func IsValidEventType(eventType string) bool {
	_, ok := knownEventTypes[strings.TrimSpace(eventType)]
	return ok
}

// ChannelMatchesEvent checks whether a channel subscribed to events with
// minSeverity should receive ev.
func ChannelMatchesEvent(events []string, minSeverity string, ev Event) bool {
	if SeverityRank(ev.Severity) < SeverityRank(Severity(minSeverity)) {
		return false
	}
	if len(events) == 0 {
		return true
	}
	for _, subscribed := range events {
		if subscribed == "*" || subscribed == ev.Type {
			return true
		}
	}
	return false
}

// SignPayload computes the X-Aelion-Signature-256 header value using HMAC-SHA256.
func SignPayload(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func severityColorDiscord(s Severity) int {
	switch s {
	case SeverityCritical:
		return 0xEF4444
	case SeverityWarning:
		return 0xF59E0B
	default:
		return 0x3B82F6
	}
}

func severityLabel(s Severity) string {
	switch s {
	case SeverityCritical:
		return "CRITICAL"
	case SeverityWarning:
		return "WARNING"
	default:
		return "INFO"
	}
}

// FormatPayload renders ev according to the channel type.
func FormatPayload(channelType ChannelType, deliveryID string, ev Event) ([]byte, error) {
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now().UTC()
	}
	if ev.Severity == "" {
		ev.Severity = SeverityInfo
	}
	switch channelType {
	case ChannelDiscord:
		return FormatDiscordPayload(ev)
	case ChannelSlack:
		return FormatSlackPayload(ev)
	default:
		return FormatWebhookPayload(deliveryID, ev)
	}
}

// FormatDiscordPayload builds a Discord webhook embed payload.
func FormatDiscordPayload(ev Event) ([]byte, error) {
	fields := []map[string]any{
		{"name": "Event", "value": "`" + ev.Type + "`", "inline": true},
		{"name": "Severity", "value": severityLabel(ev.Severity), "inline": true},
	}
	if ev.ResourceID != "" {
		label := "Resource"
		if ev.ResourceType != "" {
			label = strings.ToUpper(ev.ResourceType[:1]) + ev.ResourceType[1:]
		}
		fields = append(fields, map[string]any{
			"name":   label,
			"value":  "`" + ev.ResourceID + "`",
			"inline": true,
		})
	}
	for _, k := range sortedMetadataKeys(ev.Metadata) {
		fields = append(fields, map[string]any{
			"name":   k,
			"value":  truncateText(fmt.Sprint(ev.Metadata[k]), 256),
			"inline": true,
		})
	}
	payload := map[string]any{
		"embeds": []map[string]any{
			{
				"title":       truncateText(ev.Title, 256),
				"description": truncateText(ev.Message, 2048),
				"color":       severityColorDiscord(ev.Severity),
				"fields":      fields,
				"timestamp":   ev.Timestamp.UTC().Format(time.RFC3339),
				"footer": map[string]any{
					"text": "Aelion Cloud Alerting",
				},
			},
		},
	}
	return json.Marshal(payload)
}

// FormatSlackPayload builds a Slack Block Kit webhook payload.
func FormatSlackPayload(ev Event) ([]byte, error) {
	headerText := truncateText(fmt.Sprintf("[%s] %s", severityLabel(ev.Severity), ev.Title), 150)
	blocks := []map[string]any{
		{
			"type": "header",
			"text": map[string]any{
				"type":  "plain_text",
				"text":  headerText,
				"emoji": false,
			},
		},
		{
			"type": "section",
			"text": map[string]any{
				"type": "mrkdwn",
				"text": truncateText(ev.Message, 2900),
			},
		},
	}

	contextElems := []map[string]any{
		{"type": "mrkdwn", "text": fmt.Sprintf("*Event:* `%s`", ev.Type)},
		{"type": "mrkdwn", "text": fmt.Sprintf("*Severity:* %s", severityLabel(ev.Severity))},
	}
	if ev.ResourceID != "" {
		contextElems = append(contextElems, map[string]any{
			"type": "mrkdwn",
			"text": fmt.Sprintf("*Resource:* `%s`", ev.ResourceID),
		})
	}
	for _, k := range sortedMetadataKeys(ev.Metadata) {
		if len(contextElems) >= 10 {
			break
		}
		contextElems = append(contextElems, map[string]any{
			"type": "mrkdwn",
			"text": fmt.Sprintf("*%s:* %s", k, truncateText(fmt.Sprint(ev.Metadata[k]), 128)),
		})
	}
	blocks = append(blocks, map[string]any{
		"type":     "context",
		"elements": contextElems,
	})

	payload := map[string]any{
		"text":   fmt.Sprintf("[%s] %s: %s", severityLabel(ev.Severity), ev.Title, ev.Message),
		"blocks": blocks,
	}
	return json.Marshal(payload)
}

// FormatWebhookPayload builds the signed generic JSON webhook payload.
func FormatWebhookPayload(deliveryID string, ev Event) ([]byte, error) {
	payload := map[string]any{
		"id":           deliveryID,
		"event":        ev.Type,
		"severity":     string(ev.Severity),
		"title":        ev.Title,
		"message":      ev.Message,
		"resourceType": ev.ResourceType,
		"resourceId":   ev.ResourceID,
		"metadata":     ev.Metadata,
		"timestamp":    ev.Timestamp.UTC().Format(time.RFC3339),
	}
	return json.Marshal(payload)
}

func sortedMetadataKeys(m map[string]any) []string {
	if len(m) == 0 {
		return nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func truncateText(s string, maxLen int) string {
	if maxLen <= 0 || len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	return s[:maxLen-3] + "..."
}
