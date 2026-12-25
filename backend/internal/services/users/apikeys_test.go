package users

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestValidateAPIKeyPermissions(t *testing.T) {
	t.Run("rejects empty and legacy non-dotted permissions", func(t *testing.T) {
		invalidSets := [][]string{
			nil,
			{},
			{""},
			{"   "},
			{"read"},
			{"read", "write"},
			{"servers.*"},
			{"SERVERS.READ"},
			{"servers.read", "legacy"},
			{"bad perm.read"},
		}
		for _, perms := range invalidSets {
			_, err := ValidateAPIKeyPermissions(perms)
			require.NotNil(t, err, "expected error for %v", perms)
			assert.Equal(t, "VALIDATION_ERROR", err.Code)
		}
	})

	t.Run("accepts explicit dotted permissions and wildcard with deduplication", func(t *testing.T) {
		got, err := ValidateAPIKeyPermissions([]string{"servers.read", "jobs.read.all", "servers.read", " nodes.read "})
		require.Nil(t, err)
		assert.Equal(t, []string{"servers.read", "jobs.read.all", "nodes.read"}, got)

		star, err := ValidateAPIKeyPermissions([]string{"*"})
		require.Nil(t, err)
		assert.Equal(t, []string{"*"}, star)
	})

	t.Run("CreateAPIKey rejects nil or empty permissions at service layer", func(t *testing.T) {
		applog.InitTest()
		stub := &uStubDB{}
		st := &store.Store{Queries: db.New(stub)}
		cfg := &config.Config{}
		svc := NewService(st, nil, cfg, roles.NewStaticService(), settings.NewService(st, cfg), nil)

		_, err := svc.CreateAPIKey(context.Background(), "u1", "Empty", nil, nil)
		require.NotNil(t, err)
		assert.Equal(t, "VALIDATION_ERROR", err.Code)

		_, err = svc.CreateAPIKey(context.Background(), "u1", "Legacy", []string{"read", "write"}, nil)
		require.NotNil(t, err)
		assert.Equal(t, "VALIDATION_ERROR", err.Code)
	})
}
