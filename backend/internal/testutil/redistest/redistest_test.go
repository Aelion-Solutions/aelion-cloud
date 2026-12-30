package redistest

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestTakeDownFailsCommandsAndKeepsPort(t *testing.T) {
	mr := miniredis.RunT(t)
	addr := mr.Addr()
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { _ = rdb.Close() })

	TakeDown(t, mr)

	other := miniredis.NewMiniRedis()
	if err := other.StartAddr(addr); err == nil {
		other.Close()
		t.Fatalf("another redis could take over %s", addr)
	}
	if err := rdb.SetNX(context.Background(), "k", 1, time.Minute).Err(); err == nil {
		t.Fatal("expected an error while redis is down")
	}
}
