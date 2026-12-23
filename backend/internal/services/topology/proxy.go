package topology

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/domain/serverguards"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
)

func (s *Service) ValidateProxyServerID(ctx context.Context, proxyServerID any) *common.ServiceError {
	if proxyServerID == nil {
		return nil
	}
	id, ok := proxyServerID.(string)
	if !ok {
		return common.Err("proxyServerId must be a string", "INVALID_PROXY")
	}
	if id == "" {
		return nil
	}
	server, err := s.q.GetServerByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return common.Err("Proxy server not found: "+id, "INVALID_PROXY")
	}
	if err != nil {
		return common.Err(err.Error(), "INVALID_PROXY")
	}
	sw := mappers.ServerSoftwareFromDb(string(server.Software))
	if !serverguards.IsProxySoftware(sw) {
		return common.Err(
			`Server "`+server.Name+`" is not proxy software (got `+mappers.ServerSoftwareToJSON(sw)+`)`,
			"INVALID_PROXY",
		)
	}
	return nil
}

func ExtractProxyConfig(serverConfig []byte) (proxyServerID, proxyRole string, ok bool) {
	if len(serverConfig) == 0 {
		return "", "", false
	}
	var raw map[string]any
	if json.Unmarshal(serverConfig, &raw) != nil {
		return "", "", false
	}
	v, exists := raw["proxyServerId"]
	if !exists || v == nil {
		return "", "", false
	}
	id, idOK := v.(string)
	if !idOK || id == "" {
		return "", "", false
	}
	role := "backend"
	if rv, roleExists := raw["proxyRole"]; roleExists && rv != nil {
		if rs, rsOK := rv.(string); rsOK {
			switch rs {
			case "lobby", "backend", "try":
				role = rs
			}
		}
	}
	return id, role, true
}
