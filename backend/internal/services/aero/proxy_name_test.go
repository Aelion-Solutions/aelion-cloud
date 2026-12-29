package aero

import (
	"context"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
)

func TestServerPayloadUsesTheNameOnTheProxy(t *testing.T) {
	custom, blank := "Lobby 1", " "
	for _, tc := range []struct {
		configName *string
		want       string
	}{
		{nil, "Survival"},
		{&blank, "Survival"},
		{&custom, "Lobby_1"},
	} {
		payload := (&Service{stats: servers.NewStatsCache()}).toServerPayload(context.Background(), serverPayloadInput{
			ID: "s1", Name: "Survival", ProxyConfigName: tc.configName, SelfStatusLoaded: true,
		})
		if payload.ProxyName != tc.want || payload.Name != "Survival" {
			t.Errorf("proxyName = %q, name = %q, want %q", payload.ProxyName, payload.Name, tc.want)
		}
	}
}
