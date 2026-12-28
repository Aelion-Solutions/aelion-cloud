package aero

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

const (
	BroadcastTypeChat      = "chat"
	BroadcastTypeTitle     = "title"
	BroadcastTypeActionBar = "actionbar"

	maxBroadcastMessageLen  = 500
	maxBroadcastSubtitleLen = 300
	maxBroadcastTimingMs    = 60000
	aeroBroadcastTimeout    = 8 * time.Second
)

// BroadcastInput configures POST /api/servers/{id}/broadcast and Aero POST /v1/broadcast.
type BroadcastInput struct {
	Type          string   `json:"type,omitempty"`
	Message       string   `json:"message"`
	Subtitle      string   `json:"subtitle,omitempty"`
	FadeInMs      *int32   `json:"fadeInMs,omitempty"`
	StayMs        *int32   `json:"stayMs,omitempty"`
	FadeOutMs     *int32   `json:"fadeOutMs,omitempty"`
	TargetPlayers []string `json:"targetPlayers,omitempty"`
}

// BroadcastResult describes how a server broadcast was delivered.
type BroadcastResult struct {
	Delivered bool   `json:"delivered"`
	Method    string `json:"method"`
	Type      string `json:"type"`
}

var controlTextSanitizer = strings.NewReplacer("\r", "", "\n", "")

func sanitizeBroadcastText(raw string, maxLen int) string {
	cleaned := strings.TrimSpace(controlTextSanitizer.Replace(raw))
	out := make([]rune, 0, len(cleaned))
	for _, r := range cleaned {
		if r < 0x20 || r == 0x7f {
			continue
		}
		out = append(out, r)
	}
	s := strings.TrimSpace(string(out))
	if maxLen > 0 && len(s) > maxLen {
		s = s[:maxLen]
	}
	return s
}

func clampBroadcastTimingMs(v *int32) *int32 {
	if v == nil {
		return nil
	}
	clamped := *v
	if clamped < 0 {
		clamped = 0
	}
	if clamped > maxBroadcastTimingMs {
		clamped = maxBroadcastTimingMs
	}
	return &clamped
}

const maxBroadcastTargetPlayers = 256

// NormalizeBroadcastInput validates and sanitizes a BroadcastInput.
func NormalizeBroadcastInput(in BroadcastInput) (BroadcastInput, *common.ServiceError) {
	bType := strings.ToLower(strings.TrimSpace(in.Type))
	if bType == "" {
		bType = BroadcastTypeChat
	}
	switch bType {
	case BroadcastTypeChat, BroadcastTypeTitle, BroadcastTypeActionBar:
	default:
		return BroadcastInput{}, common.Err("type must be one of chat, title, or actionbar", "VALIDATION_ERROR")
	}

	msg := sanitizeBroadcastText(in.Message, maxBroadcastMessageLen)
	if msg == "" {
		return BroadcastInput{}, common.Err("message is required", "VALIDATION_ERROR")
	}
	subtitle := sanitizeBroadcastText(in.Subtitle, maxBroadcastSubtitleLen)

	if len(in.TargetPlayers) > maxBroadcastTargetPlayers {
		return BroadcastInput{}, common.Err("targetPlayers exceeds maximum limit of 256 players", "VALIDATION_ERROR")
	}
	var targets []string
	for _, t := range in.TargetPlayers {
		if cleaned := sanitizeBroadcastText(t, 64); cleaned != "" {
			targets = append(targets, cleaned)
		}
	}

	return BroadcastInput{
		Type:          bType,
		Message:       msg,
		Subtitle:      subtitle,
		FadeInMs:      clampBroadcastTimingMs(in.FadeInMs),
		StayMs:        clampBroadcastTimingMs(in.StayMs),
		FadeOutMs:     clampBroadcastTimingMs(in.FadeOutMs),
		TargetPlayers: targets,
	}, nil
}

func jsonTextComponent(text string) string {
	raw, err := json.Marshal(struct {
		Text string `json:"text"`
	}{Text: text})
	if err != nil {
		return `{"text":""}`
	}
	return string(raw)
}

func msToTicks(ms int32, fallback int32) int32 {
	if ms < 0 {
		return fallback
	}
	return ms / 50
}

// FormatFallbackBroadcastCommands produces daemon console commands when Aero
// POST /v1/broadcast is unavailable on a server or older Aero plugin version.
func FormatFallbackBroadcastCommands(software db.ServerSoftware, in BroadcastInput) []string {
	msg := sanitizeBroadcastText(in.Message, maxBroadcastMessageLen)
	sub := sanitizeBroadcastText(in.Subtitle, maxBroadcastSubtitleLen)
	if msg == "" {
		return nil
	}

	combined := msg
	if sub != "" {
		combined = msg + " - " + sub
	}

	switch software {
	case db.ServerSoftwareBUNGEECORD:
		return []string{"alert " + combined}
	case db.ServerSoftwareVELOCITY:
		return []string{"say " + combined}
	default:
		switch in.Type {
		case BroadcastTypeActionBar:
			return []string{"title @a actionbar " + jsonTextComponent(msg)}
		case BroadcastTypeTitle:
			cmds := make([]string, 0, 3)
			if in.FadeInMs != nil || in.StayMs != nil || in.FadeOutMs != nil {
				fadeIn := int32(10)
				stay := int32(70)
				fadeOut := int32(20)
				if in.FadeInMs != nil {
					fadeIn = msToTicks(*in.FadeInMs, fadeIn)
				}
				if in.StayMs != nil {
					stay = msToTicks(*in.StayMs, stay)
				}
				if in.FadeOutMs != nil {
					fadeOut = msToTicks(*in.FadeOutMs, fadeOut)
				}
				cmds = append(cmds, fmt.Sprintf("title @a times %d %d %d", fadeIn, stay, fadeOut))
			}
			if sub != "" {
				cmds = append(cmds, "title @a subtitle "+jsonTextComponent(sub))
			}
			cmds = append(cmds, "title @a title "+jsonTextComponent(msg))
			return cmds
		default:
			return []string{"say " + msg}
		}
	}
}

func buildAeroBroadcastProto(serverID string, in BroadcastInput) *types.AeroBroadcastRequest {
	req := &types.AeroBroadcastRequest{
		ServerId:      serverID,
		Type:          in.Type,
		Message:       in.Message,
		TargetPlayers: in.TargetPlayers,
	}
	if in.Subtitle != "" {
		sub := in.Subtitle
		req.Subtitle = &sub
	}
	if in.FadeInMs != nil {
		v := *in.FadeInMs
		req.FadeInMs = &v
	}
	if in.StayMs != nil {
		v := *in.StayMs
		req.StayMs = &v
	}
	if in.FadeOutMs != nil {
		v := *in.FadeOutMs
		req.FadeOutMs = &v
	}
	return req
}

// BroadcastViaAeroOnly attempts delivery exclusively via Aero control POST
// /v1/broadcast (no console fallback). Used by graceful_drain so it can fall
// back to its own countdown console format when Aero /v1/broadcast is absent.
func (s *Service) BroadcastViaAeroOnly(ctx context.Context, serverID string, input BroadcastInput) error {
	if s == nil || s.nodes == nil || s.q == nil {
		return errors.New("aero service unavailable")
	}
	norm, svcErr := NormalizeBroadcastInput(input)
	if svcErr != nil {
		return errors.New(svcErr.Message)
	}
	server, err := s.q.GetServerByID(ctx, serverID)
	if err != nil {
		return err
	}
	if server.NodeID == "" || !SoftwareSupportsAero(server.Software) {
		return errors.New("server does not support aero broadcast")
	}
	res := s.nodes.RequestNodeControl(ctx, server.NodeID, controls.AeroBroadcast(buildAeroBroadcastProto(server.ID, norm)), aeroBroadcastTimeout, true)
	if res == nil || !res.Success {
		if res != nil && res.Error != "" {
			return errors.New(res.Error)
		}
		return errors.New("aero broadcast failed")
	}
	return nil
}

// BroadcastToServer delivers a chat, title, or actionbar broadcast to serverID.
// It tries Aero control POST /v1/broadcast first and cleanly falls back to
// daemon console commands (say / title @a / alert) if the server does not
// support Aero /v1/broadcast yet.
func (s *Service) BroadcastToServer(ctx context.Context, serverID string, input BroadcastInput) (BroadcastResult, *common.ServiceError) {
	norm, svcErr := NormalizeBroadcastInput(input)
	if svcErr != nil {
		return BroadcastResult{}, svcErr
	}
	if s == nil || s.q == nil || s.nodes == nil {
		return BroadcastResult{}, common.Err("Aero broadcast service unavailable", "SERVICE_UNAVAILABLE")
	}

	server, err := s.q.GetServerByID(ctx, serverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return BroadcastResult{}, common.Err("Server not found", "NOT_FOUND")
	}
	if err != nil {
		return BroadcastResult{}, common.Err("Failed to load server", "FETCH_ERROR")
	}
	if server.NodeID == "" {
		return BroadcastResult{}, common.Err("Server has no assigned node", "NO_NODE")
	}

	if SoftwareSupportsAero(server.Software) {
		res := s.nodes.RequestNodeControl(ctx, server.NodeID, controls.AeroBroadcast(buildAeroBroadcastProto(server.ID, norm)), aeroBroadcastTimeout, true)
		if res != nil && res.Success {
			return BroadcastResult{
				Delivered: true,
				Method:    "aero",
				Type:      norm.Type,
			}, nil
		}
	}

	cmds := FormatFallbackBroadcastCommands(server.Software, norm)
	if len(cmds) == 0 {
		return BroadcastResult{}, common.Err("Failed to format broadcast command", "VALIDATION_ERROR")
	}
	for _, cmd := range cmds {
		if !s.nodes.SendConsoleCommand(ctx, server.NodeID, server.ID, cmd) {
			return BroadcastResult{}, common.Err("Node is not connected or console broadcast failed", "NODE_OFFLINE")
		}
	}
	return BroadcastResult{
		Delivered: true,
		Method:    "console_fallback",
		Type:      norm.Type,
	}, nil
}
