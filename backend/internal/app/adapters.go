package app

import (
	"context"
	"errors"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
)

type pluginInstallerAdapter struct {
	svc *plugins.Service
}

func (a pluginInstallerAdapter) InstallAllOnDaemon(ctx context.Context, serverID string) error {
	if err := a.svc.InstallAllOnDaemon(ctx, serverID); err != nil {
		return errors.New(err.Message)
	}
	return nil
}

type offlinePurgerAdapter struct {
	svc  *groups.Service
	life *groups.NodeLifecycle
}

func (a offlinePurgerAdapter) PurgeOfflineEphemeral(ctx context.Context, connected []string) error {
	_, err := a.svc.PurgeEphemeralGroupServersOnOfflineNodes(ctx, connected, a.life)
	return err
}
