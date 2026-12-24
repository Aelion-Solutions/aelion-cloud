package routes

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"google.golang.org/protobuf/types/known/timestamppb"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
)

func trimConsoleCommand(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	return trimmed, trimmed != ""
}

// RegisterServerCommand mounts POST /api/servers/{id}/command so both JWT
// sessions and API keys with servers.console can send console commands
// without relying on the JWT-only PanelService Connect-RPC interceptor.
func (d *Deps) RegisterServerCommand(r chi.Router) {
	access := d.ServersAccess
	log := applog.With("api")

	// POST /api/servers/{id}/command
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.console")).Post("/{id}/command", func(w http.ResponseWriter, r *http.Request) {
		p := principal(r)
		if p == nil {
			respond.Unauthorized(w, "")
			return
		}

		id := chi.URLParam(r, "id")
		var body struct {
			Command string `json:"command"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		commandText, ok := trimConsoleCommand(body.Command)
		if !ok {
			respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Command cannot be empty")
			return
		}

		server, err := d.q().GetServerByID(r.Context(), id)
		if err != nil {
			respond.NotFound(w, "Server")
			return
		}
		if !ensureServerAccess(w, r, access, server.ID, serverssvc.AccessOperator) {
			return
		}

		if d.ConsoleCmdLimiter != nil && !d.ConsoleCmdLimiter.Allow(r.Context(), p.UserID, server.ID) {
			msg := fmt.Sprintf("Too many console commands. Max %d commands per %d seconds.",
				serverssvc.ConsoleCommandMaxPerWindow, int(serverssvc.ConsoleCommandWindow/time.Second))
			respond.Error(w, http.StatusTooManyRequests, "RATE_LIMITED", msg)
			return
		}

		echoedLine := &types.ConsoleLine{
			ServerId:  server.ID,
			Timestamp: timestamppb.New(time.Now()),
			Type:      types.ConsoleLineType_CONSOLE_LINE_COMMAND,
			Content:   "> " + commandText,
		}
		if d.Console != nil {
			if err := d.Console.AddMessage(r.Context(), server.ID, types.ConsoleLineType_CONSOLE_LINE_COMMAND, "> "+commandText); err != nil {
				log.Error("Failed to persist console command echo", "serverId", server.ID, "error", err)
			}
		}
		if d.Bus != nil {
			d.Bus.PublishConsole(server.ID, &types.ConsoleEvent{Event: &types.ConsoleEvent_Line{Line: echoedLine}})
		}

		result := d.Nodes.Manager().RequestNodeControl(r.Context(), server.NodeID, controls.ConsoleCommandFromPayload(server.ID, commandText, p.UserID), 0, false)
		if result == nil {
			respond.Error(w, http.StatusServiceUnavailable, "NODE_NOT_CONNECTED", "Node not connected")
			return
		}
		if !result.Success {
			errMsg := result.Error
			if errMsg == "" {
				errMsg = "Console command failed"
			}
			respond.Error(w, http.StatusBadGateway, "COMMAND_FAILED", errMsg)
			return
		}

		d.Audit.FromRequest(r, p.UserID, p.Username, "command", "console", server.ID, map[string]any{
			"command": commandText,
		})
		respond.Success(w, map[string]any{
			"success": true,
			"command": commandText,
		})
	})
}
