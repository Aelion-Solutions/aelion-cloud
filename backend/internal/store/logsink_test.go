package store

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestLogSinkCloseDrainsQueuedChannelRecords(t *testing.T) {
	t.Cleanup(func() { applog.SetSink(nil) })

	inFirstExec := make(chan struct{})
	releaseExec := make(chan struct{})
	var once sync.Once

	fdb := &fakeDBTX{
		execFn: func(_ context.Context, call int, _ string, _ ...any) error {
			if call == 1 {
				once.Do(func() {
					close(inFirstExec)
					<-releaseExec
				})
			}
			return nil
		},
	}
	st := &Store{Queries: db.New(fdb)}
	sink := NewLogSink(st, nil)

	// Fill first batch of 100 so worker enters Exec and blocks.
	for i := 0; i < 100; i++ {
		sink.Write(applog.Record{Level: "INFO", Source: "system", Message: fmt.Sprintf("batch-%d", i)})
	}
	select {
	case <-inFirstExec:
	case <-time.After(3 * time.Second):
		close(releaseExec)
		t.Fatal("timed out waiting for worker to enter Exec")
	}

	// Queue 25 additional records directly in sink.ch while worker is busy, then immediately Close().
	for i := 0; i < 25; i++ {
		sink.Write(applog.Record{Level: "WARN", Source: "api", Message: fmt.Sprintf("queued-%d", i)})
	}

	closeDone := make(chan struct{})
	go func() {
		sink.Close()
		close(closeDone)
	}()
	// Release the blocked flush so Close triggers ctx.Done and drains sink.ch.
	close(releaseExec)

	select {
	case <-closeDone:
	case <-time.After(5 * time.Second):
		t.Fatal("LogSink.Close did not finish draining")
	}

	require.Equal(t, 125, fdb.count(), "Close must drain all queued records in l.ch before returning")
}
