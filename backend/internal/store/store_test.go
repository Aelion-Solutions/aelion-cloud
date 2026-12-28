package store

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestApplyPoolDefaultsAndRetryBudget(t *testing.T) {
	// Default MaxConns >= 32 and MinConns == 4 when DSN does not specify them.
	t.Setenv("DB_MAX_CONNS", "")
	cfg, err := pgxpool.ParseConfig("postgres://user:pass@127.0.0.1:5432/testdb?sslmode=disable")
	require.NoError(t, err)
	applyPoolDefaults(cfg, "postgres://user:pass@127.0.0.1:5432/testdb?sslmode=disable")
	require.NotNil(t, cfg.AfterConnect)
	require.GreaterOrEqual(t, cfg.MaxConns, int32(defaultMinMaxPoolConns))
	require.Equal(t, defaultMinPoolConns, cfg.MinConns)

	// DB_MAX_CONNS override is respected and MinConns clamps to MaxConns.
	t.Setenv("DB_MAX_CONNS", "2")
	cfg2, err := pgxpool.ParseConfig("postgres://user:pass@127.0.0.1:5432/testdb?sslmode=disable")
	require.NoError(t, err)
	applyPoolDefaults(cfg2, "postgres://user:pass@127.0.0.1:5432/testdb?sslmode=disable")
	require.Equal(t, int32(2), cfg2.MaxConns)
	require.Equal(t, int32(2), cfg2.MinConns)

	// Explicit pool_max_conns / pool_min_conns in DSN are preserved.
	dsnExplicit := "postgres://user:pass@127.0.0.1:5432/testdb?sslmode=disable&pool_max_conns=12&pool_min_conns=3"
	cfg3, err := pgxpool.ParseConfig(dsnExplicit)
	require.NoError(t, err)
	applyPoolDefaults(cfg3, dsnExplicit)
	require.Equal(t, int32(12), cfg3.MaxConns)
	require.Equal(t, int32(3), cfg3.MinConns)

	// Retry budget parsing: default, duration, integer seconds, and short connect_timeout cap.
	t.Setenv("DB_CONNECT_RETRY_TIMEOUT", "")
	require.Equal(t, defaultConnectRetryBudget, resolveConnectRetryBudget(0))
	require.Equal(t, 2*time.Second, resolveConnectRetryBudget(time.Second))

	t.Setenv("DB_CONNECT_RETRY_TIMEOUT", "45s")
	require.Equal(t, 45*time.Second, resolveConnectRetryBudget(0))

	t.Setenv("DB_CONNECT_RETRY_TIMEOUT", "10")
	require.Equal(t, 10*time.Second, resolveConnectRetryBudget(0))
}

func sendMinimalPGFrame(w io.Writer, msgType byte, payload []byte) error {
	hdr := make([]byte, 5)
	hdr[0] = msgType
	binary.BigEndian.PutUint32(hdr[1:], uint32(len(payload)+4))
	if _, err := w.Write(hdr); err != nil {
		return err
	}
	if len(payload) > 0 {
		_, err := w.Write(payload)
		return err
	}
	return nil
}

func serveMinimalPG(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	for {
		var lenBuf [4]byte
		if _, err := io.ReadFull(conn, lenBuf[:]); err != nil {
			return
		}
		n := binary.BigEndian.Uint32(lenBuf[:])
		if n < 4 || n > 65536 {
			return
		}
		body := make([]byte, n-4)
		if _, err := io.ReadFull(conn, body); err != nil {
			return
		}
		if len(body) >= 4 && binary.BigEndian.Uint32(body[:4]) == 80877103 {
			_, _ = conn.Write([]byte{'N'})
			continue
		}
		_ = sendMinimalPGFrame(conn, 'R', []byte{0, 0, 0, 0})
		_ = sendMinimalPGFrame(conn, 'S', []byte("standard_conforming_strings\x00on\x00"))
		_ = sendMinimalPGFrame(conn, 'S', []byte("client_encoding\x00UTF8\x00"))
		_ = sendMinimalPGFrame(conn, 'Z', []byte{'I'})
		break
	}
	for {
		var hdr [5]byte
		if _, err := io.ReadFull(conn, hdr[:]); err != nil {
			return
		}
		n := binary.BigEndian.Uint32(hdr[1:])
		if n < 4 || n > 65536 {
			return
		}
		if n > 4 {
			payload := make([]byte, n-4)
			if _, err := io.ReadFull(conn, payload); err != nil {
				return
			}
		}
		switch hdr[0] {
		case 'Q':
			_ = sendMinimalPGFrame(conn, 'I', nil)
			_ = sendMinimalPGFrame(conn, 'Z', []byte{'I'})
		case 'S':
			_ = sendMinimalPGFrame(conn, 'Z', []byte{'I'})
		case 'X':
			return
		}
	}
}

func TestConnectRetriesUntilPostgresReady(t *testing.T) {
	t.Setenv("DB_MAX_CONNS", "4")
	t.Setenv("DB_CONNECT_RETRY_TIMEOUT", "5s")

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = ln.Close() }()

	// Reject first 2 connections immediately, then serve a valid PG handshake on attempt 3+.
	var attempts atomic.Int32
	go func() {
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			if attempts.Add(1) <= 2 {
				_ = conn.Close()
				continue
			}
			go serveMinimalPG(conn)
		}
	}()

	dsn := "postgres://user:pass@" + ln.Addr().String() + "/testdb?sslmode=disable"
	st, err := Connect(context.Background(), dsn)
	require.NoError(t, err)
	require.NotNil(t, st)
	st.Close()
	require.GreaterOrEqual(t, attempts.Load(), int32(3))
}

func TestConnectRespectsCanceledContext(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := ln.Addr().String()
	_ = ln.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	st, err := Connect(ctx, "postgres://user:pass@"+addr+"/testdb?sslmode=disable")
	require.Nil(t, st)
	require.Error(t, err)
	require.Contains(t, err.Error(), "ping database")
}

func TestEnumArrayEncodingWithRegisteredTypes(t *testing.T) {
	m := pgtype.NewMap()
	registerPair := func(name string, enumOID, arrayOID uint32) {
		enumType := &pgtype.Type{Name: name, OID: enumOID, Codec: &pgtype.EnumCodec{}}
		arrayType := &pgtype.Type{Name: "_" + name, OID: arrayOID, Codec: &pgtype.ArrayCodec{ElementType: enumType}}
		m.RegisterTypes([]*pgtype.Type{enumType, arrayType})
	}
	registerPair("server_access_level", 20001, 20002)
	registerPair("job_type", 20003, 20004)
	registerPair("job_status", 20005, 20006)

	cases := []struct {
		name     string
		arrayOID uint32
		value    any
	}{
		{
			name:     "server_access_level slice",
			arrayOID: 20002,
			value:    []db.ServerAccessLevel{db.ServerAccessLevelVIEWER, db.ServerAccessLevelOPERATOR, db.ServerAccessLevelOWNER},
		},
		{
			name:     "job_type slice",
			arrayOID: 20004,
			value:    []db.JobType{db.JobTypeSERVERSTART, db.JobTypeSYSTEMCLEANUP},
		},
		{
			name:     "job_status slice",
			arrayOID: 20006,
			value:    []db.JobStatus{db.JobStatusPENDING, db.JobStatusCOMPLETED},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, format := range []int16{pgtype.BinaryFormatCode, pgtype.TextFormatCode} {
				plan := m.PlanEncode(tc.arrayOID, format, tc.value)
				require.NotNil(t, plan, "expected encode plan for format %d", format)
				encoded, err := plan.Encode(tc.value, nil)
				require.NoError(t, err)
				require.NotEmpty(t, encoded)
			}
		})
	}
}
