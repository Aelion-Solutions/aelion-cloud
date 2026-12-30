package app

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCheckRedis(t *testing.T) {
	server := miniredis.RunT(t)
	server.RequireAuth("right")

	require.NoError(t, checkRedis(context.Background(), "redis://:right@"+server.Addr()+"/0"))
	require.ErrorContains(t, checkRedis(context.Background(), "redis://:wrong@"+server.Addr()+"/0"), "WRONGPASS")

	err := checkRedis(context.Background(), "redis://:secret@host:port/0")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "secret")
}

func TestCheckPostgresErrorsHideThePassword(t *testing.T) {
	for _, url := range []string{"postgresql://u:secret@127.0.0.1:1/db", "postgresql://u:secret@host:port/db"} {
		err := checkPostgres(context.Background(), url)
		require.Error(t, err)
		assert.NotContains(t, err.Error(), "secret")
	}
}
