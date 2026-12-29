package notifications

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/protobuf/types/known/timestamppb"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	servicespb "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

type staticResolver struct {
	ips map[string][]net.IP
}

func (r staticResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	ips, ok := r.ips[host]
	if !ok {
		return nil, errors.New("no such host")
	}
	out := make([]net.IPAddr, len(ips))
	for i, ip := range ips {
		out[i] = net.IPAddr{IP: ip}
	}
	return out, nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// mockNotifDB implements db.DBTX in memory without any sockets.
type mockNotifDB struct {
	mu         sync.Mutex
	channels   map[string]db.NotificationChannel
	deliveries []db.NotificationDelivery
	failQuery  string
}

func newMockNotifDB() *mockNotifDB {
	return &mockNotifDB{channels: make(map[string]db.NotificationChannel)}
}

func queryName(sql string) string {
	line := sql
	if idx := strings.IndexByte(sql, '\n'); idx >= 0 {
		line = sql[:idx]
	}
	line = strings.TrimSpace(strings.TrimPrefix(line, "-- name: "))
	if idx := strings.IndexByte(line, ' '); idx >= 0 {
		return line[:idx]
	}
	return line
}

type fakeRow struct {
	scanFn func(dest ...any) error
}

func (r fakeRow) Scan(dest ...any) error { return r.scanFn(dest...) }

type fakeRows struct {
	idx   int
	items []func(dest ...any) error
	err   error
}

func (r *fakeRows) Close()                                       {}
func (r *fakeRows) Err() error                                   { return r.err }
func (r *fakeRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *fakeRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *fakeRows) Values() ([]any, error)                       { return nil, nil }
func (r *fakeRows) RawValues() [][]byte                          { return nil }
func (r *fakeRows) Conn() *pgx.Conn                              { return nil }
func (r *fakeRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *fakeRows) Scan(dest ...any) error { return r.items[r.idx-1](dest...) }

func scanChannel(c db.NotificationChannel) func(dest ...any) error {
	return func(dest ...any) error {
		*(dest[0].(*string)) = c.ID
		*(dest[1].(*string)) = c.Name
		*(dest[2].(*string)) = c.Type
		*(dest[3].(*string)) = c.UrlEncrypted
		*(dest[4].(*string)) = c.UrlDisplay
		*(dest[5].(**string)) = c.SecretEncrypted
		*(dest[6].(*[]string)) = c.Events
		*(dest[7].(*bool)) = c.Enabled
		*(dest[8].(*string)) = c.MinSeverity
		*(dest[9].(*int32)) = c.CooldownSec
		*(dest[10].(*time.Time)) = c.CreatedAt
		*(dest[11].(*time.Time)) = c.UpdatedAt
		return nil
	}
}

func scanDelivery(d db.NotificationDelivery) func(dest ...any) error {
	return func(dest ...any) error {
		*(dest[0].(*string)) = d.ID
		*(dest[1].(**string)) = d.ChannelID
		*(dest[2].(*string)) = d.ChannelName
		*(dest[3].(*string)) = d.EventType
		*(dest[4].(*string)) = d.Severity
		*(dest[5].(**string)) = d.ResourceID
		*(dest[6].(*string)) = d.PayloadSummary
		*(dest[7].(*string)) = d.Status
		*(dest[8].(**int32)) = d.HttpStatus
		*(dest[9].(*int32)) = d.Attempts
		*(dest[10].(**string)) = d.Error
		*(dest[11].(*time.Time)) = d.DeliveredAt
		return nil
	}
}

func (m *mockNotifDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	name := queryName(sql)
	if m.failQuery == name {
		return pgconn.CommandTag{}, errors.New("db error")
	}
	switch name {
	case "DeleteNotificationChannel":
		id := args[0].(string)
		if _, ok := m.channels[id]; ok {
			delete(m.channels, id)
			return pgconn.NewCommandTag("DELETE 1"), nil
		}
		return pgconn.NewCommandTag("DELETE 0"), nil
	case "PruneNotificationDeliveries":
		limit := int(args[0].(int32))
		if len(m.deliveries) > limit {
			removed := len(m.deliveries) - limit
			m.deliveries = m.deliveries[:limit]
			return pgconn.NewCommandTag("DELETE " + string(rune('0'+removed))), nil
		}
		return pgconn.NewCommandTag("DELETE 0"), nil
	}
	return pgconn.CommandTag{}, nil
}

func (m *mockNotifDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	name := queryName(sql)
	if m.failQuery == name {
		return nil, errors.New("db error")
	}
	switch name {
	case "ListNotificationChannels":
		items := make([]func(dest ...any) error, 0, len(m.channels))
		for _, c := range m.channels {
			items = append(items, scanChannel(c))
		}
		return &fakeRows{items: items}, nil
	case "ListEnabledNotificationChannels":
		items := make([]func(dest ...any) error, 0, len(m.channels))
		for _, c := range m.channels {
			if c.Enabled {
				items = append(items, scanChannel(c))
			}
		}
		return &fakeRows{items: items}, nil
	case "ListNotificationDeliveries":
		limit := int(args[0].(int32))
		items := make([]func(dest ...any) error, 0, min(limit, len(m.deliveries)))
		for i := 0; i < len(m.deliveries) && i < limit; i++ {
			items = append(items, scanDelivery(m.deliveries[i]))
		}
		return &fakeRows{items: items}, nil
	}
	return &fakeRows{}, nil
}

func (m *mockNotifDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	m.mu.Lock()
	defer m.mu.Unlock()
	name := queryName(sql)
	if m.failQuery == name {
		return fakeRow{scanFn: func(...any) error { return errors.New("db error") }}
	}
	switch name {
	case "GetNotificationChannelByID":
		id := args[0].(string)
		c, ok := m.channels[id]
		if !ok {
			return fakeRow{scanFn: func(...any) error { return pgx.ErrNoRows }}
		}
		return fakeRow{scanFn: scanChannel(c)}
	case "InsertNotificationChannel":
		now := time.Now().UTC()
		c := db.NotificationChannel{
			ID:              args[0].(string),
			Name:            args[1].(string),
			Type:            args[2].(string),
			UrlEncrypted:    args[3].(string),
			UrlDisplay:      args[4].(string),
			SecretEncrypted: args[5].(*string),
			Events:          args[6].([]string),
			Enabled:         args[7].(bool),
			MinSeverity:     args[8].(string),
			CooldownSec:     args[9].(int32),
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		m.channels[c.ID] = c
		return fakeRow{scanFn: scanChannel(c)}
	case "UpdateNotificationChannel":
		id := args[0].(string)
		prev, ok := m.channels[id]
		if !ok {
			return fakeRow{scanFn: func(...any) error { return pgx.ErrNoRows }}
		}
		c := db.NotificationChannel{
			ID:              id,
			Name:            args[1].(string),
			Type:            args[2].(string),
			UrlEncrypted:    args[3].(string),
			UrlDisplay:      args[4].(string),
			SecretEncrypted: args[5].(*string),
			Events:          args[6].([]string),
			Enabled:         args[7].(bool),
			MinSeverity:     args[8].(string),
			CooldownSec:     args[9].(int32),
			CreatedAt:       prev.CreatedAt,
			UpdatedAt:       time.Now().UTC(),
		}
		m.channels[id] = c
		return fakeRow{scanFn: scanChannel(c)}
	case "InsertNotificationDelivery":
		d := db.NotificationDelivery{
			ID:             args[0].(string),
			ChannelID:      args[1].(*string),
			ChannelName:    args[2].(string),
			EventType:      args[3].(string),
			Severity:       args[4].(string),
			ResourceID:     args[5].(*string),
			PayloadSummary: args[6].(string),
			Status:         args[7].(string),
			HttpStatus:     args[8].(*int32),
			Attempts:       args[9].(int32),
			Error:          args[10].(*string),
			DeliveredAt:    args[11].(time.Time),
		}
		m.deliveries = append([]db.NotificationDelivery{d}, m.deliveries...)
		return fakeRow{scanFn: scanDelivery(d)}
	}
	return fakeRow{scanFn: func(...any) error { return pgx.ErrNoRows }}
}

func TestCryptoEncryptDecryptAndMasking(t *testing.T) {
	mgr := secrets.NewManager()
	mgr.SetMasterSecret("master-secret-for-unit-tests-1234567890")
	c := NewCrypto(mgr, "jwt-fallback-secret-1234567890")

	enc, err := c.Encrypt("https://discord.com/api/webhooks/123456789/super-secret-token")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if !strings.HasPrefix(enc, encVersionMaster+":") {
		t.Fatalf("expected master prefix, got %q", enc)
	}
	dec, err := c.Decrypt(enc)
	if err != nil || dec != "https://discord.com/api/webhooks/123456789/super-secret-token" {
		t.Fatalf("Decrypt = (%q, %v)", dec, err)
	}

	// Fallback when master secret is empty.
	cFallback := NewCrypto(secrets.NewManager(), "jwt-fallback-secret-1234567890")
	encFB, err := cFallback.Encrypt("secret-hmac")
	if err != nil || !strings.HasPrefix(encFB, encVersionFallback+":") {
		t.Fatalf("fallback Encrypt = (%q, %v)", encFB, err)
	}
	if decFB, err := c.Decrypt(encFB); err != nil || decFB != "secret-hmac" {
		t.Fatalf("Decrypt fallback via master crypto = (%q, %v)", decFB, err)
	}

	// Tampered / malformed / missing key errors.
	if _, err := c.Decrypt("bad-format"); err == nil {
		t.Fatal("expected error for malformed ciphertext")
	}
	if _, err := c.Decrypt("v9:unknown:scope:aaa:bbb"); err == nil {
		t.Fatal("expected error for unknown prefix")
	}
	if _, err := NewCrypto(nil, "").Encrypt("x"); err == nil {
		t.Fatal("expected error with no key")
	}

	// URL masking must never leak tokens or queries.
	maskedDiscord := MaskWebhookURL("https://discord.com/api/webhooks/1234567890/superSecretTokenXYZ?wait=true")
	if strings.Contains(maskedDiscord, "superSecretTokenXYZ") || strings.Contains(maskedDiscord, "wait=true") {
		t.Fatalf("masked discord URL leaked secret: %q", maskedDiscord)
	}
	if !strings.HasPrefix(maskedDiscord, "https://discord.com/api/webhooks/") {
		t.Fatalf("unexpected masked discord URL: %q", maskedDiscord)
	}
	maskedRoot := MaskWebhookURL("https://hooks.example.com/?token=abc")
	if strings.Contains(maskedRoot, "abc") {
		t.Fatalf("masked root URL leaked query: %q", maskedRoot)
	}
	if got := MaskWebhookURL("://bad"); got != "https://••••" {
		t.Fatalf("bad URL mask = %q", got)
	}
}

func TestPayloadFormattingAndHMACSigning(t *testing.T) {
	ev := Event{
		Type:         EventNodeOffline,
		Severity:     SeverityCritical,
		Title:        "Node Offline",
		Message:      "Node node-1 disconnected",
		ResourceType: "node",
		ResourceID:   "node-1",
		Metadata:     map[string]any{"region": "eu-west", "attempt": 1},
		Timestamp:    time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC),
	}

	discordRaw, err := FormatPayload(ChannelDiscord, "del_1", ev)
	if err != nil {
		t.Fatalf("FormatDiscordPayload: %v", err)
	}
	var discord map[string]any
	if err := json.Unmarshal(discordRaw, &discord); err != nil {
		t.Fatalf("unmarshal discord: %v", err)
	}
	embeds, _ := discord["embeds"].([]any)
	if len(embeds) != 1 {
		t.Fatalf("expected 1 embed, got %d", len(embeds))
	}

	slackRaw, err := FormatPayload(ChannelSlack, "del_1", ev)
	if err != nil {
		t.Fatalf("FormatSlackPayload: %v", err)
	}
	var slack map[string]any
	if err := json.Unmarshal(slackRaw, &slack); err != nil {
		t.Fatalf("unmarshal slack: %v", err)
	}
	blocks, _ := slack["blocks"].([]any)
	if len(blocks) != 3 {
		t.Fatalf("expected 3 slack blocks, got %d", len(blocks))
	}

	whRaw, err := FormatPayload(ChannelWebhook, "del_1", ev)
	if err != nil {
		t.Fatalf("FormatWebhookPayload: %v", err)
	}
	sig := SignPayload("my-signing-secret", whRaw)
	mac := hmac.New(sha256.New, []byte("my-signing-secret"))
	_, _ = mac.Write(whRaw)
	wantSig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if sig != wantSig {
		t.Fatalf("signature = %q, want %q", sig, wantSig)
	}

	// ChannelMatchesEvent
	if !ChannelMatchesEvent([]string{"*"}, "warning", Event{Type: EventNodeOffline, Severity: SeverityCritical}) {
		t.Fatal("wildcard + critical >= warning should match")
	}
	if ChannelMatchesEvent([]string{"*"}, "critical", Event{Type: EventNodeOnline, Severity: SeverityInfo}) {
		t.Fatal("info < critical should not match")
	}
	if ChannelMatchesEvent([]string{EventNodeOffline}, "info", Event{Type: EventServerCrashed, Severity: SeverityWarning}) {
		t.Fatal("unsubscribed event should not match")
	}
}

func TestServiceCRUDSSRFAndTestDelivery(t *testing.T) {
	applog.InitTest()
	mdb := newMockNotifDB()
	q := db.New(mdb)
	crypto := NewCrypto(nil, "test-secret-0123456789abcdef0123456789")

	var gotSig, gotEvent, gotDeliveryID string
	var gotBody []byte
	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			gotSig = r.Header.Get("X-Aelion-Signature-256")
			gotEvent = r.Header.Get("X-Aelion-Event")
			gotDeliveryID = r.Header.Get("X-Aelion-Delivery-Id")
			gotBody, _ = io.ReadAll(r.Body)
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
				Header:     make(http.Header),
			}, nil
		}),
	}
	resolver := staticResolver{
		ips: map[string][]net.IP{
			"hooks.example.com": {net.ParseIP("93.184.216.34")},
			"internal.local":    {net.ParseIP("10.0.0.5")},
		},
	}

	svc := NewService(q, crypto, Options{
		HTTPClient: client,
		Resolver:   resolver,
		BackoffFn:  func(int) time.Duration { return 0 },
	})
	ctx := context.Background()

	// SSRF blocking checks.
	for _, badURL := range []string{
		"http://127.0.0.1/hook",
		"http://169.254.169.254/latest/meta-data",
		"http://internal.local/hook",
		"ftp://hooks.example.com/hook",
		"",
	} {
		if _, err := svc.CreateChannel(ctx, CreateChannelInput{
			Name: "bad", Type: "webhook", URL: badURL,
		}); err == nil || err.Code != "VALIDATION_ERROR" {
			t.Fatalf("expected SSRF validation error for %q, got %+v", badURL, err)
		}
	}

	// Validation errors for bad name/type/event/severity/cooldown.
	if _, err := svc.CreateChannel(ctx, CreateChannelInput{Name: "", Type: "webhook", URL: "https://hooks.example.com/a"}); err == nil {
		t.Fatal("expected name validation error")
	}
	if _, err := svc.CreateChannel(ctx, CreateChannelInput{Name: "x", Type: "email", URL: "https://hooks.example.com/a"}); err == nil {
		t.Fatal("expected type validation error")
	}
	if _, err := svc.CreateChannel(ctx, CreateChannelInput{Name: "x", Type: "webhook", URL: "https://hooks.example.com/a", Events: []string{"nope.event"}}); err == nil {
		t.Fatal("expected event validation error")
	}

	secret := "whsec_topsecret"
	created, svcErr := svc.CreateChannel(ctx, CreateChannelInput{
		Name:   "Ops Webhook",
		Type:   "webhook",
		URL:    "https://hooks.example.com/v1/secret-token-path",
		Secret: &secret,
		Events: []string{EventNodeOffline, EventServerCrashed},
	})
	if svcErr != nil {
		t.Fatalf("CreateChannel: %+v", svcErr)
	}
	if !created.HasSecret {
		t.Fatal("expected hasSecret=true")
	}
	if strings.Contains(created.URLDisplay, "secret-token-path") {
		t.Fatalf("URLDisplay leaked path token: %q", created.URLDisplay)
	}

	// TestChannel sends signed request and records delivery.
	res, svcErr := svc.TestChannel(ctx, created.ID)
	if svcErr != nil || !res.Delivered || res.StatusCode != 200 {
		t.Fatalf("TestChannel = (%+v, %+v)", res, svcErr)
	}
	if gotEvent != EventTestPing || gotDeliveryID == "" {
		t.Fatalf("unexpected headers: event=%q delivery=%q", gotEvent, gotDeliveryID)
	}
	if want := SignPayload(secret, gotBody); gotSig != want {
		t.Fatalf("HMAC header = %q, want %q", gotSig, want)
	}

	// Update channel: clear secret, change severity & cooldown.
	newName := "Ops Webhook Renamed"
	newSev := "warning"
	newCD := int32(60)
	updated, svcErr := svc.UpdateChannel(ctx, created.ID, UpdateChannelInput{
		Name:        &newName,
		ClearSecret: true,
		MinSeverity: &newSev,
		CooldownSec: &newCD,
		HasEvents:   true,
		Events:      []string{"*"},
	})
	if svcErr != nil || updated.Name != newName || updated.HasSecret || updated.MinSeverity != "warning" || updated.CooldownSec != 60 {
		t.Fatalf("UpdateChannel = (%+v, %+v)", updated, svcErr)
	}

	channels, err := svc.ListChannels(ctx)
	if err != nil || len(channels) != 1 {
		t.Fatalf("ListChannels = (%d, %v)", len(channels), err)
	}
	deliveries, err := svc.ListDeliveries(ctx, 50)
	if err != nil || len(deliveries) != 1 || deliveries[0].Status != "delivered" {
		t.Fatalf("ListDeliveries = (%+v, %v)", deliveries, err)
	}

	if err := svc.DeleteChannel(ctx, created.ID); err != nil {
		t.Fatalf("DeleteChannel: %+v", err)
	}
	if err := svc.DeleteChannel(ctx, created.ID); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("expected NOT_FOUND on second delete, got %+v", err)
	}
}

func TestRetriesCooldownAndEventListener(t *testing.T) {
	applog.InitTest()
	mdb := newMockNotifDB()
	q := db.New(mdb)
	crypto := NewCrypto(nil, "test-secret-0123456789abcdef0123456789")

	var attempts atomic.Int32
	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			n := attempts.Add(1)
			code := http.StatusInternalServerError
			if n >= 3 {
				code = http.StatusNoContent
			}
			return &http.Response{
				StatusCode: code,
				Body:       io.NopCloser(strings.NewReader("")),
				Header:     make(http.Header),
			}, nil
		}),
	}
	resolver := staticResolver{
		ips: map[string][]net.IP{"discord.com": {net.ParseIP("162.159.135.232")}},
	}

	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	var nowMu sync.Mutex
	getNow := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		nowMu.Lock()
		now = now.Add(d)
		nowMu.Unlock()
	}

	svc := NewService(q, crypto, Options{
		HTTPClient:  client,
		Resolver:    resolver,
		MaxAttempts: 3,
		BackoffFn:   func(int) time.Duration { return 0 },
		Now:         getNow,
	})
	ctx := context.Background()
	cd := int32(120)
	_, svcErr := svc.CreateChannel(ctx, CreateChannelInput{
		Name:        "Discord Ops",
		Type:        "discord",
		URL:         "https://discord.com/api/webhooks/111/tok",
		Events:      []string{"*"},
		CooldownSec: &cd,
	})
	if svcErr != nil {
		t.Fatalf("CreateChannel: %+v", svcErr)
	}

	// First emit triggers 3 attempts (500, 500, 204).
	ev := Event{Type: EventNodeOffline, Severity: SeverityCritical, Title: "Node Offline", Message: "node-1 down", ResourceID: "node-1"}
	svc.Emit(ctx, ev)
	// Second emit within cooldown for same (channel, event, resource) is deduplicated.
	svc.Emit(ctx, ev)
	// Different resourceID is NOT deduplicated.
	svc.Emit(ctx, Event{Type: EventNodeOffline, Severity: SeverityCritical, Title: "Node Offline", Message: "node-2 down", ResourceID: "node-2"})

	// Advance past cooldown and emit again.
	advance(121 * time.Second)
	svc.Emit(ctx, ev)

	if err := svc.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}
	// First job took 3 attempts; jobs 2 and 3 took 1 attempt each (status 204).
	if got := attempts.Load(); got != 5 {
		t.Fatalf("attempts = %d, want 5", got)
	}
	deliveries, _ := svc.ListDeliveries(ctx, 50)
	if len(deliveries) != 3 {
		t.Fatalf("deliveries = %d, want 3", len(deliveries))
	}

	// Test listener event translation directly.
	ch := make(chan *servicespb.PanelEvent, 16)
	state := &listenerState{groups: map[string]groupAlertState{}}
	// Use a fresh service with 0 cooldown to count emitted events via listener.
	var listenerHits atomic.Int32
	svc2 := NewService(q, crypto, Options{
		HTTPClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			listenerHits.Add(1)
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
		})},
		Resolver:  resolver,
		BackoffFn: func(int) time.Duration { return 0 },
	})
	// Update channel cooldown to 0 so all distinct listener events dispatch.
	zero := int32(0)
	chs, _ := svc2.ListChannels(ctx)
	_, _ = svc2.UpdateChannel(ctx, chs[0].ID, UpdateChannelInput{CooldownSec: &zero})

	reason := "crash_loop_circuit_open"
	svc2.handlePanelEvent(ctx, state, &servicespb.PanelEvent{Event: &servicespb.PanelEvent_NodeDisconnected{NodeDisconnected: "n1"}})
	svc2.handlePanelEvent(ctx, state, &servicespb.PanelEvent{Event: &servicespb.PanelEvent_NodeConnected{NodeConnected: "n1"}})
	svc2.handlePanelEvent(ctx, state, &servicespb.PanelEvent{Event: &servicespb.PanelEvent_NodeHeartbeat{NodeHeartbeat: &types.NodeHeartbeat{
		NodeId:             "n1",
		AllocatedResources: &types.NodeResources{Memory: 9500, Disk: 95000},
		Resources:          &types.NodeResources{Memory: 10000, Disk: 100000},
	}}})
	svc2.handlePanelEvent(ctx, state, &servicespb.PanelEvent{Event: &servicespb.PanelEvent_ServerStatusChanged{ServerStatusChanged: &types.ServerStatusEvent{
		ServerId: "s1", Status: types.ServerStatus_SERVER_STATUS_CRASHED, Reason: &reason,
	}}})
	svc2.handlePanelEvent(ctx, state, &servicespb.PanelEvent{Event: &servicespb.PanelEvent_ServerStatusChanged{ServerStatusChanged: &types.ServerStatusEvent{
		ServerId: "s2", Status: types.ServerStatus_SERVER_STATUS_CRASHED,
	}}})
	svc2.handlePanelEvent(ctx, state, &servicespb.PanelEvent{Event: &servicespb.PanelEvent_GroupUpdated{GroupUpdated: &types.ServerGroup{
		Id: "g1", Name: "Lobby",
		Scaling: &types.GroupScaling{
			LastScaleEvent: &types.GroupScaleEvent{
				Message:   "Heal circuit breaker tripped: 3 crashes",
				Timestamp: timestamppb.New(now),
			},
		},
		TemplateDeploy: &types.GroupTemplateDeploy{
			Rollout: &types.GroupTemplateDeployRollout{Mode: types.TemplateRolloutMode_TEMPLATE_ROLLOUT_MODE_GRADUAL},
		},
	}}})
	// Rollout finishes -> group.rollout_completed
	svc2.handlePanelEvent(ctx, state, &servicespb.PanelEvent{Event: &servicespb.PanelEvent_GroupUpdated{GroupUpdated: &types.ServerGroup{
		Id: "g1", Name: "Lobby", Status: types.GroupStatus_GROUP_STATUS_ACTIVE,
	}}})
	_ = svc2.Close(ctx)
	_ = ch
	if listenerHits.Load() < 7 {
		t.Fatalf("expected >=7 alerts from listener, got %d", listenerHits.Load())
	}
}

type fakeSubscriber struct {
	ch chan *servicespb.PanelEvent
}

func (f *fakeSubscriber) SubscribePanel() (<-chan *servicespb.PanelEvent, func()) {
	return f.ch, func() {}
}

func TestNotificationsEdgeCasesAndErrorBranches(t *testing.T) {
	applog.InitTest()
	mdb := newMockNotifDB()
	q := db.New(mdb)
	crypto := NewCrypto(nil, "test-secret-0123456789abcdef0123456789")
	resolver := staticResolver{
		ips: map[string][]net.IP{
			"hooks.example.com": {net.ParseIP("93.184.216.34")},
		},
	}

	// Default backoff progression.
	if defaultBackoff(1) != time.Second || defaultBackoff(2) != 3*time.Second || defaultBackoff(3) != 5*time.Second {
		t.Fatal("unexpected defaultBackoff values")
	}

	// Non-retryable 400 vs retryable 429 vs network error.
	var calls400 atomic.Int32
	svc400 := NewService(q, crypto, Options{
		HTTPClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			calls400.Add(1)
			return &http.Response{StatusCode: http.StatusBadRequest, Body: io.NopCloser(strings.NewReader("bad")), Header: make(http.Header)}, nil
		})},
		Resolver:    resolver,
		MaxAttempts: 3,
		BackoffFn:   func(int) time.Duration { return 0 },
	})
	ctx := context.Background()
	ch, svcErr := svc400.CreateChannel(ctx, CreateChannelInput{
		Name: "Slack Ops", Type: "slack", URL: "https://hooks.example.com/services/AAA/BBB",
	})
	if svcErr != nil {
		t.Fatalf("CreateChannel slack: %+v", svcErr)
	}
	res := svc400.deliver(ctx, mdb.channels[ch.ID], Event{Type: EventBackupFailed, Severity: SeverityWarning, Title: "Backup", Message: "Failed"}, 3)
	if res.Delivered || res.StatusCode != 400 || calls400.Load() != 1 {
		t.Fatalf("expected 400 to stop after 1 attempt, got res=%+v calls=%d", res, calls400.Load())
	}

	// 429 retries and network error retries.
	var callsNet atomic.Int32
	svcNet := NewService(q, crypto, Options{
		HTTPClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			if callsNet.Add(1) == 1 {
				return &http.Response{StatusCode: http.StatusTooManyRequests, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
			}
			return nil, errors.New("connection reset")
		})},
		Resolver:    resolver,
		MaxAttempts: 3,
		BackoffFn:   func(int) time.Duration { return 0 },
	})
	resNet := svcNet.deliver(ctx, mdb.channels[ch.ID], Event{Type: EventBackupFailed, Severity: SeverityWarning, Title: "Backup", Message: "Failed"}, 3)
	if resNet.Delivered || callsNet.Load() != 3 || !strings.Contains(resNet.Error, "connection reset") {
		t.Fatalf("expected 3 attempts ending in network error, got res=%+v calls=%d", resNet, callsNet.Load())
	}

	// Decrypt error & blocked URL error during deliver.
	badCh := mdb.channels[ch.ID]
	badCh.UrlEncrypted = "corrupted"
	if r := svcNet.deliver(ctx, badCh, Event{Type: EventTestPing, Severity: SeverityInfo}, 1); r.Delivered || !strings.Contains(r.Error, "decrypt") {
		t.Fatalf("expected decrypt error, got %+v", r)
	}
	badSecCh := mdb.channels[ch.ID]
	badSec := "corrupted"
	badSecCh.SecretEncrypted = &badSec
	if r := svcNet.deliver(ctx, badSecCh, Event{Type: EventTestPing, Severity: SeverityInfo}, 1); r.Delivered || !strings.Contains(r.Error, "secret") {
		t.Fatalf("expected secret decrypt error, got %+v", r)
	}

	// UpdateChannel validation & error paths.
	if _, err := svc400.UpdateChannel(ctx, "missing", UpdateChannelInput{}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("expected NOT_FOUND, got %+v", err)
	}
	empty := ""
	if _, err := svc400.UpdateChannel(ctx, ch.ID, UpdateChannelInput{Name: &empty}); err == nil {
		t.Fatal("expected empty name validation error")
	}
	badType := "irc"
	if _, err := svc400.UpdateChannel(ctx, ch.ID, UpdateChannelInput{Type: &badType}); err == nil {
		t.Fatal("expected invalid type error")
	}
	badURL := "http://127.0.0.1/x"
	if _, err := svc400.UpdateChannel(ctx, ch.ID, UpdateChannelInput{URL: &badURL}); err == nil {
		t.Fatal("expected invalid URL error")
	}
	badSev := "mega"
	if _, err := svc400.UpdateChannel(ctx, ch.ID, UpdateChannelInput{MinSeverity: &badSev}); err == nil {
		t.Fatal("expected invalid severity error")
	}
	badCD := int32(-1)
	if _, err := svc400.UpdateChannel(ctx, ch.ID, UpdateChannelInput{CooldownSec: &badCD}); err == nil {
		t.Fatal("expected invalid cooldown error")
	}
	if _, err := svc400.UpdateChannel(ctx, ch.ID, UpdateChannelInput{HasEvents: true, Events: []string{"invalid.ev"}}); err == nil {
		t.Fatal("expected invalid event error")
	}
	goodURL := "https://hooks.example.com/services/NEW/TOK"
	newSec := "new-secret"
	enabled := false
	if _, err := svc400.UpdateChannel(ctx, ch.ID, UpdateChannelInput{URL: &goodURL, Secret: &newSec, Enabled: &enabled}); err != nil {
		t.Fatalf("UpdateChannel valid: %+v", err)
	}

	// TestChannel missing.
	if _, err := svc400.TestChannel(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("expected NOT_FOUND for TestChannel, got %+v", err)
	}

	// ListDeliveries clamping (0 -> 50, 999 -> 500).
	if _, err := svc400.ListDeliveries(ctx, 0); err != nil {
		t.Fatalf("ListDeliveries(0): %v", err)
	}
	if _, err := svc400.ListDeliveries(ctx, 999); err != nil {
		t.Fatalf("ListDeliveries(999): %v", err)
	}

	// StartEventListener + capacity_degraded + rollout_failed transitions.
	sub := &fakeSubscriber{ch: make(chan *servicespb.PanelEvent, 4)}
	lCtx, lCancel := context.WithCancel(ctx)
	svc400.StartEventListener(lCtx, sub)
	sub.ch <- &servicespb.PanelEvent{Event: &servicespb.PanelEvent_GroupUpdated{GroupUpdated: &types.ServerGroup{
		Id: "g2", Name: "Games",
		Scaling: &types.GroupScaling{LastScaleEvent: &types.GroupScaleEvent{Message: "Capacity degraded: 0 healthy"}},
		TemplateDeploy: &types.GroupTemplateDeploy{
			Rollout: &types.GroupTemplateDeployRollout{Mode: types.TemplateRolloutMode_TEMPLATE_ROLLOUT_MODE_FULL},
		},
	}}}
	sub.ch <- &servicespb.PanelEvent{Event: &servicespb.PanelEvent_GroupUpdated{GroupUpdated: &types.ServerGroup{
		Id: "g2", Name: "Games", Status: types.GroupStatus_GROUP_STATUS_ERROR,
	}}}
	lCancel()
	_ = svc400.Close(ctx)
	_ = svcNet.Close(ctx)

	// Truncation & masking helpers.
	if got := truncateText("abcdef", 3); got != "abc" {
		t.Fatalf("truncateText(3) = %q", got)
	}
	if got := truncateText("abcdefghij", 7); got != "abcd..." {
		t.Fatalf("truncateText(7) = %q", got)
	}
	if got := MaskWebhookURL("https://hooks.example.com"); got != "https://hooks.example.com" {
		t.Fatalf("MaskWebhookURL root = %q", got)
	}
	if got := sanitizeLogField("a\nb\rc"); got != "abc" {
		t.Fatalf("sanitizeLogField = %q", got)
	}

	// Additional error branches & helper edge cases for >=90% coverage.
	if _, err := svc400.CreateChannel(ctx, CreateChannelInput{Name: "a", Type: "webhook", URL: "https://hooks.example.com/a", MinSeverity: &badSev}); err == nil {
		t.Fatal("expected bad minSeverity")
	}
	if _, err := svc400.CreateChannel(ctx, CreateChannelInput{Name: "a", Type: "webhook", URL: "https://hooks.example.com/a", CooldownSec: &badCD}); err == nil {
		t.Fatal("expected bad cooldownSec")
	}
	mdb.failQuery = "ListNotificationChannels"
	if _, err := svc400.ListChannels(ctx); err == nil {
		t.Fatal("expected ListChannels DB error")
	}
	mdb.failQuery = "DeleteNotificationChannel"
	if err := svc400.DeleteChannel(ctx, ch.ID); err == nil {
		t.Fatal("expected DeleteChannel DB error")
	}
	mdb.failQuery = "ListEnabledNotificationChannels"
	svc400.Emit(ctx, Event{Type: EventNodeOffline, Severity: SeverityCritical})
	mdb.failQuery = ""

	// URL resolver parser edge cases (port, userinfo, IPv6 bracket, empty host).
	if err := validateURLWithResolver(ctx, "https://user:pass@hooks.example.com:8443/p?x=1", false, resolver); err != nil {
		t.Fatalf("valid URL with port/userinfo failed: %v", err)
	}
	if err := validateURLWithResolver(ctx, "https://[::1]:443/x", false, resolver); err == nil {
		t.Fatal("expected IPv6 loopback rejected")
	}
	if err := validateURLWithResolver(ctx, "https:///nohost", false, resolver); err == nil {
		t.Fatal("expected empty host rejected")
	}
	if err := validateURLWithResolver(ctx, "ftp://hooks.example.com/x", false, resolver); err == nil {
		t.Fatal("expected ftp scheme rejected")
	}

	// mapChannel fallback display & empty events.
	mapped := mapChannel(db.NotificationChannel{ID: "c1", Name: "n", Type: "webhook"})
	if mapped.URLDisplay != "https://••••" || len(mapped.Events) != 0 {
		t.Fatalf("unexpected mapChannel defaults: %+v", mapped)
	}

	// Crypto keyForPrefix error paths.
	cNoMaster := NewCrypto(nil, "fb")
	if _, err := cNoMaster.keyForPrefix(encVersionMaster); err == nil {
		t.Fatal("expected master unavailable")
	}
	cNoFB := NewCrypto(secrets.NewManager(), "")
	if _, err := cNoFB.keyForPrefix(encVersionFallback); err == nil {
		t.Fatal("expected fallback unavailable")
	}
	if _, err := cNoFB.keyForPrefix(encVersionMaster); err == nil {
		t.Fatal("expected unlocked master error")
	}
	var nilCrypto *Crypto
	if _, err := nilCrypto.keyForPrefix(encVersionMaster); err == nil {
		t.Fatal("expected nil crypto error")
	}

	// Queue full drop + enqueue after close.
	svcFull := NewService(q, crypto, Options{QueueSize: 1, MaxWorkers: 1, Resolver: resolver, BackoffFn: func(int) time.Duration { return 0 }})
	svcFull.closed = true
	svcFull.enqueue(deliveryJob{channel: mdb.channels[ch.ID], event: Event{Type: EventNodeOffline}})
	if err := svcFull.Close(context.Background()); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// Default HTTPClient construction + payload defaults + listener no-ops + normalizeEvents edge cases.
	svcDefault := NewService(q, crypto, Options{})
	if svcDefault.client == nil {
		t.Fatal("expected default SSRF-safe HTTP client")
	}
	if _, err := FormatPayload(ChannelWebhook, "d1", Event{Type: EventNodeOnline}); err != nil {
		t.Fatalf("FormatPayload defaults: %v", err)
	}
	if !ChannelMatchesEvent(nil, "info", Event{Type: EventNodeOnline, Severity: SeverityInfo}) {
		t.Fatal("empty channel events should match any event meeting severity")
	}
	if evs, err := normalizeEvents([]string{"", "node.offline", "node.offline"}); err != nil || len(evs) != 1 {
		t.Fatalf("normalizeEvents dedupe = (%v, %+v)", evs, err)
	}
	if evs, err := normalizeEvents([]string{"  "}); err != nil || len(evs) != 1 || evs[0] != "*" {
		t.Fatalf("normalizeEvents blank = (%v, %+v)", evs, err)
	}
	if !svcDefault.allowByCooldown("c1", "e1", "r1", 0) {
		t.Fatal("zero cooldown should always allow")
	}
	// Listener ignores nil/non-alertable events.
	st := &listenerState{groups: map[string]groupAlertState{}}
	svcDefault.handleNodeHeartbeatAlert(ctx, nil, time.Now())
	svcDefault.handleNodeHeartbeatAlert(ctx, &types.NodeHeartbeat{NodeId: "n1", AllocatedResources: &types.NodeResources{Memory: 100}, Resources: &types.NodeResources{Memory: 1000}}, time.Now())
	svcDefault.handleServerStatusAlert(ctx, nil, time.Now())
	svcDefault.handleServerStatusAlert(ctx, &types.ServerStatusEvent{ServerId: "s1", Status: types.ServerStatus_SERVER_STATUS_RUNNING}, time.Now())
	svcDefault.handleGroupUpdatedAlert(ctx, st, nil, time.Now())
	svcDefault.handlePanelEvent(ctx, st, &servicespb.PanelEvent{Event: &servicespb.PanelEvent_NodeDisconnected{NodeDisconnected: ""}})
	svcDefault.handlePanelEvent(ctx, st, &servicespb.PanelEvent{Event: &servicespb.PanelEvent_NodeConnected{NodeConnected: ""}})
	// Cancel context during retry backoff.
	cCtx, cCancel := context.WithCancel(ctx)
	cCancel()
	svcBackoff := NewService(q, crypto, Options{
		HTTPClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 500, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
		})},
		Resolver:    resolver,
		MaxAttempts: 2,
		BackoffFn:   func(int) time.Duration { return time.Second },
	})
	rCancel := svcBackoff.deliver(cCtx, mdb.channels[ch.ID], Event{Type: EventNodeOffline, Severity: SeverityCritical}, 2)
	if rCancel.Delivered {
		t.Fatal("expected cancelled retry to fail")
	}
	var nilSvc *Service
	if err := nilSvc.Close(ctx); err != nil {
		t.Fatalf("nilSvc.Close: %v", err)
	}
	nilSvc.Emit(ctx, Event{Type: EventNodeOffline})
}

func TestRolloutEndAlerts(t *testing.T) {
	applog.InitTest()
	rolling := &types.GroupTemplateDeploy{
		Rollout: &types.GroupTemplateDeployRollout{Mode: types.TemplateRolloutMode_TEMPLATE_ROLLOUT_MODE_GRADUAL},
	}
	scaling := func(message string, open bool) *types.GroupScaling {
		return &types.GroupScaling{HealCircuitOpen: open, LastScaleEvent: &types.GroupScaleEvent{Message: message}}
	}
	for _, tc := range []struct {
		name string
		next *types.ServerGroup
		want string
	}{
		{"completed", &types.ServerGroup{Status: types.GroupStatus_GROUP_STATUS_ACTIVE, Scaling: scaling("Gradual template rollout complete", false)}, EventGroupRolloutCompleted},
		{"cancelled", &types.ServerGroup{Status: types.GroupStatus_GROUP_STATUS_ACTIVE, Scaling: scaling("Template rollout cancelled", false)}, ""},
		{"stopped", &types.ServerGroup{Status: types.GroupStatus_GROUP_STATUS_ERROR, TemplateDeploy: rolling, Scaling: scaling("Rollout stopped: the new version failed to start 3 times", true)}, EventGroupHealCircuitOpen},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewService(db.New(newMockNotifDB()), NewCrypto(nil, "test-secret-0123456789abcdef0123456789"), Options{
				HTTPClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
				})},
				Resolver: staticResolver{ips: map[string][]net.IP{"hooks.example.com": {net.ParseIP("93.184.216.34")}}},
			})
			ctx := context.Background()
			if _, err := svc.CreateChannel(ctx, CreateChannelInput{Name: "Ops", Type: "slack", URL: "https://hooks.example.com/services/A/B", Events: []string{"*"}}); err != nil {
				t.Fatal(err)
			}
			state := &listenerState{groups: map[string]groupAlertState{}}
			svc.handleGroupUpdatedAlert(ctx, state, &types.ServerGroup{Id: "g1", Name: "Lobby", TemplateDeploy: rolling}, time.Now())
			tc.next.Id, tc.next.Name = "g1", "Lobby"
			svc.handleGroupUpdatedAlert(ctx, state, tc.next, time.Now())
			if err := svc.Close(ctx); err != nil {
				t.Fatal(err)
			}
			deliveries, _ := svc.ListDeliveries(ctx, 10)
			var got []string
			for _, d := range deliveries {
				got = append(got, d.EventType)
			}
			if strings.Join(got, ",") != tc.want {
				t.Fatalf("alerts = %v, want %q", got, tc.want)
			}
		})
	}
}
