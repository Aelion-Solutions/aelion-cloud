// groupscaler.go starts the group auto-scaler loop (ports startGroupAutoScaler).
package loops

import (
	"context"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ha"
)

const groupScalerInterval = 30 * time.Second

// GroupScaler wraps the groups.AutoScaler periodic loop.
type GroupScaler struct {
	scaler *groups.AutoScaler
}

func NewGroupScaler(svc *groups.Service) *GroupScaler {
	scaler := svc.Scaler()
	svc.SetScaler(scaler)
	return &GroupScaler{scaler: scaler}
}

func (g *GroupScaler) SetLeader(leader *ha.Manager) {
	if g != nil && g.scaler != nil {
		g.scaler.SetLeader(leader)
	}
}

func (g *GroupScaler) StartLoop(ctx context.Context) {
	g.scaler.Start(ctx, groupScalerInterval)
}

func (g *GroupScaler) Scaler() *groups.AutoScaler { return g.scaler }
