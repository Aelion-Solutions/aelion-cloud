package nodes

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

func TestValidatePublicKey_RejectsOversizedRSAKey(t *testing.T) {
	t.Parallel()
	// Generate a 4096-bit key (accepted) and an 8192-bit key (rejected) — to
	// keep test runtime sub-second, construct a valid-structure 8192-bit RSA
	// public key directly with big.Int modulus of 8192 bits.
	key4096, err := rsa.GenerateKey(rand.Reader, 4096)
	require.NoError(t, err)
	der4096, err := x509.MarshalPKIXPublicKey(&key4096.PublicKey)
	require.NoError(t, err)
	pem4096 := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der4096}))
	assert.Nil(t, validatePublicKey(pem4096))

	// Construct an 8192-bit RSA public key modulus (bit 8191 set, odd).
	n8192 := make([]byte, 8192/8)
	n8192[0] = 0x80
	n8192[len(n8192)-1] = 0x01
	pub8192 := &rsa.PublicKey{N: new(rsa.PublicKey).N, E: 65537}
	pub8192.N = key4096.N.SetBytes(n8192)
	der8192, err := x509.MarshalPKIXPublicKey(pub8192)
	require.NoError(t, err)
	pem8192 := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der8192}))

	svcErr := validatePublicKey(pem8192)
	require.NotNil(t, svcErr)
	assert.Equal(t, errCodeInvalidKey, svcErr.Code)
}

type casRegisterDB struct {
	mu           sync.Mutex
	node         db.Node
	sec          db.NodeSecurity
	barrier      chan struct{}
	waiting      atomic.Int32
	registerHits atomic.Int32
}

type casRow struct {
	scan func(dest ...any) error
}

func (r casRow) Scan(dest ...any) error { return r.scan(dest...) }

func (d *casRegisterDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "RegisterNodeSecurity") {
		// Synchronize both concurrent callers right before the atomic CAS UPDATE
		// to deterministically exercise the registration TOCTOU race.
		if d.waiting.Add(1) == 2 {
			close(d.barrier)
		}
		<-d.barrier

		d.mu.Lock()
		defer d.mu.Unlock()
		expectedTok, _ := args[8].(string)
		now := time.Now()
		if d.sec.RegistrationToken != nil && *d.sec.RegistrationToken == expectedTok &&
			d.sec.TokenExpiresAt != nil && d.sec.TokenExpiresAt.After(now) {
			d.sec.RegistrationToken = nil
			d.sec.TokenExpiresAt = nil
			d.sec.IsRegistered = true
			d.registerHits.Add(1)
			return pgconn.NewCommandTag("UPDATE 1"), nil
		}
		return pgconn.NewCommandTag("UPDATE 0"), nil
	}
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (d *casRegisterDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return &stringSliceRows{}, nil
}

func (d *casRegisterDB) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	d.mu.Lock()
	node := d.node
	sec := d.sec
	d.mu.Unlock()

	switch {
	case strings.Contains(sql, "GetNodeByID"):
		return casRow{scan: func(dest ...any) error {
			*dest[0].(*string) = node.ID
			*dest[1].(*string) = node.Name
			*dest[2].(*string) = node.Hostname
			return nil
		}}
	case strings.Contains(sql, "GetNodeSecurityByNodeID"):
		return casRow{scan: func(dest ...any) error {
			// columns: id, node_id, public_key, backend_public_key, backend_private_key,
			// registration_token, token_expires_at, is_registered, ...
			*dest[0].(*string) = sec.ID
			*dest[1].(*string) = sec.NodeID
			*dest[5].(**string) = sec.RegistrationToken
			*dest[6].(**time.Time) = sec.TokenExpiresAt
			*dest[7].(*bool) = sec.IsRegistered
			return nil
		}}
	default:
		return casRow{scan: func(dest ...any) error { return pgx.ErrNoRows }}
	}
}

func TestRegister_AtomicCASPreventsConcurrentTokenReuse(t *testing.T) {
	applog.InitTest()
	cfg := &config.Config{}
	cfg.JWT.Secret = "test-secret-for-cas-registration"
	secMgr := secrets.NewManager()
	secMgr.SetMasterSecret("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")

	tmpSvc := newTokenService(cfg.JWT.Secret)
	tok, err := tmpSvc.signRegistrationToken("n-cas", "node-cas", time.Hour)
	require.NoError(t, err)
	tokHash := hashToken(tok)
	expiresAt := time.Now().Add(time.Hour)

	stub := &casRegisterDB{
		node: db.Node{ID: "n-cas", Name: "node-cas", Hostname: "cas.local"},
		sec: db.NodeSecurity{
			ID:                "sec-1",
			NodeID:            "n-cas",
			RegistrationToken: &tokHash,
			TokenExpiresAt:    &expiresAt,
		},
		barrier: make(chan struct{}),
	}
	st := &store.Store{Queries: db.New(stub)}
	settingsSvc := settings.NewService(st, cfg)
	svc := NewService(st, nil, settingsSvc, secMgr, cfg, nil, nil)

	pub, _, err := secrets.GenerateNodeKeyPair()
	require.NoError(t, err)

	var (
		wg        sync.WaitGroup
		succeeded atomic.Int32
		tokenUsed atomic.Int32
	)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, svcErr := svc.Register(context.Background(), tok, pub)
			if svcErr == nil && res != nil {
				succeeded.Add(1)
			} else if svcErr != nil && svcErr.Code == "TOKEN_USED" {
				tokenUsed.Add(1)
			}
		}()
	}
	wg.Wait()

	assert.Equal(t, int32(1), succeeded.Load(), "exactly one concurrent registration must succeed")
	assert.Equal(t, int32(1), tokenUsed.Load(), "second concurrent registration must fail with TOKEN_USED")
	assert.Equal(t, int32(1), stub.registerHits.Load(), "CAS UPDATE must commit at most once")
}

type haLivenessDB struct {
	recentIDs []string
	listErr   error
	activeMap map[string]bool
	activeErr error
}

type stringSliceRows struct {
	vals []string
	idx  int
}

func (r *stringSliceRows) Close()                                       {}
func (r *stringSliceRows) Err() error                                   { return nil }
func (r *stringSliceRows) CommandTag() pgconn.CommandTag                { return pgconn.NewCommandTag("SELECT") }
func (r *stringSliceRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *stringSliceRows) Next() bool {
	if r.idx >= len(r.vals) {
		return false
	}
	r.idx++
	return true
}
func (r *stringSliceRows) Scan(dest ...any) error {
	*dest[0].(*string) = r.vals[r.idx-1]
	return nil
}
func (r *stringSliceRows) Values() ([]any, error) { return nil, nil }
func (r *stringSliceRows) RawValues() [][]byte    { return nil }
func (r *stringSliceRows) Conn() *pgx.Conn        { return nil }

func (d *haLivenessDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("OK"), nil
}

func (d *haLivenessDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "ListRecentlyActiveNodeIDs") {
		if d.listErr != nil {
			return nil, d.listErr
		}
		return &stringSliceRows{vals: d.recentIDs}, nil
	}
	return &stringSliceRows{}, nil
}

func (d *haLivenessDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "IsNodeRecentlyActive") {
		return casRow{scan: func(dest ...any) error {
			if d.activeErr != nil {
				return d.activeErr
			}
			id, _ := args[0].(string)
			*dest[0].(*bool) = d.activeMap[id]
			return nil
		}}
	}
	return casRow{scan: func(dest ...any) error { return pgx.ErrNoRows }}
}

func TestManager_ClusterWideNodeLivenessAndFailClosed(t *testing.T) {
	applog.InitTest()
	reg := sessionregistry.New()
	reg.Register("node-local", func(*services.ControlEvent) error { return nil }, func() {})

	stub := &haLivenessDB{
		recentIDs: []string{"node-peer-replica", "node-local"},
		activeMap: map[string]bool{"node-peer-replica": true},
	}
	mgr := NewManager(reg, db.New(stub), nil, 0)

	ids, err := mgr.ClusterConnectedNodeIDs(context.Background())
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"node-local", "node-peer-replica"}, ids)

	online, err := mgr.IsNodeConnectedClusterWide(context.Background(), "node-peer-replica")
	require.NoError(t, err)
	assert.True(t, online, "peer-replica node with recent heartbeat must be treated as online")

	offline, err := mgr.IsNodeConnectedClusterWide(context.Background(), "node-truly-offline")
	require.NoError(t, err)
	assert.False(t, offline)

	// DB error must fail closed.
	stub.listErr = errors.New("db unavailable")
	_, err = mgr.ClusterConnectedNodeIDs(context.Background())
	assert.Error(t, err)
}

type fakeSyncTx struct {
	pgx.Tx
	mu        sync.Mutex
	ops       []string
	committed bool
	rolled    bool
}

func (f *fakeSyncTx) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case strings.Contains(sql, "FOR UPDATE"):
		f.ops = append(f.ops, "for_update")
	case strings.Contains(sql, "UpdateNodeAllocatedResources"):
		f.ops = append(f.ops, "update")
	}
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (f *fakeSyncTx) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	if strings.Contains(sql, "SumServerResourcesForNode") {
		f.mu.Lock()
		f.ops = append(f.ops, "sum")
		f.mu.Unlock()
		return casRow{scan: func(dest ...any) error {
			*dest[0].(*int64) = 2048
			*dest[1].(*int64) = 10240
			*dest[2].(*float64) = 2.0
			return nil
		}}
	}
	return casRow{scan: func(dest ...any) error { return pgx.ErrNoRows }}
}

func (f *fakeSyncTx) Commit(context.Context) error {
	f.committed = true
	return nil
}

func (f *fakeSyncTx) Rollback(context.Context) error {
	if !f.committed {
		f.rolled = true
	}
	return nil
}

type fakeTxBeginner struct {
	tx *fakeSyncTx
}

func (b fakeTxBeginner) Begin(context.Context) (pgx.Tx, error) { return b.tx, nil }

func TestManager_SyncAllocatedResourcesTransactional(t *testing.T) {
	applog.InitTest()
	tx := &fakeSyncTx{}
	mgr := NewManager(sessionregistry.New(), db.New(&haLivenessDB{}), nil, 0)
	mgr.txPool = fakeTxBeginner{tx: tx}

	err := mgr.SyncAllocatedResourcesFromServers(context.Background(), "n1", "")
	require.NoError(t, err)
	assert.True(t, tx.committed, "expected transaction commit")
	assert.Equal(t, []string{"for_update", "sum", "update"}, tx.ops)
}
