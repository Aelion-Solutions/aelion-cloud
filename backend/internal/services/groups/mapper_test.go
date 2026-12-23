package groups

import (
	"testing"
	"time"
)

func TestToProtoIncludesTemplateSummary(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	g := Data{
		ID:         "g1",
		Name:       "lobbies",
		Type:       "lobby",
		TemplateID: "t1",
		Template: &TemplateRef{
			ID: "t1", Name: "Lobby Template", Revision: 3, FileCount: 12,
		},
		Scaling: ScalingConfig{
			Enabled: true, MinInstances: 1, MaxInstances: 5, CooldownPeriod: 60,
			LastScaleEvent: &GroupScaleEvent{
				At: now.Format(time.RFC3339), Action: "error",
				Message: "Below minimum capacity: 0 healthy, min 1",
			},
		},
		ServerConfig:         ServerConfig{"memory": 1024, "maxPlayers": 20},
		PlayerDistribution:   "fill",
		Status:               "error",
		Mode:                 "autoscaled",
		StaticTemplatePolicy: "ignore",
		CreatedAt:            now,
		UpdatedAt:            now,
	}
	out := ToProto(g)
	if out.GetTemplate() == nil || out.GetTemplate().GetName() != "Lobby Template" {
		t.Fatalf("expected template name in proto, got %#v", out.GetTemplate())
	}
	if out.GetTemplate().GetRevision() != 3 {
		t.Fatalf("expected revision 3, got %d", out.GetTemplate().GetRevision())
	}
	if out.GetScaling() == nil || out.GetScaling().GetLastScaleEvent() == nil {
		t.Fatal("expected last scale event in proto")
	}
	if out.GetScaling().GetLastScaleEvent().GetMessage() == "" {
		t.Fatal("expected scale error message")
	}
}
