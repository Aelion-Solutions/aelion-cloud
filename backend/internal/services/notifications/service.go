// Package notifications implements the F1 Alerting & Notification Webhooks
// engine: encrypted channel storage, SSRF-safe Discord/Slack/HMAC webhook
// delivery, bounded async workers with retry/backoff, per-resource cooldown
// deduplication, and delivery ring history.
package notifications

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/netutil"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

const (
	defaultQueueSize       = 256
	defaultMaxWorkers      = 4
	defaultMaxAttempts     = 3
	defaultDeliveryTimeout = 15 * time.Second
	defaultCooldownSec     = 300
	maxCooldownSec         = 86400
	deliveryRingLimit      = 500
	maxCooldownEntries     = 4096
)

// ChannelResponse is the safe REST representation of a notification channel.
// It never exposes decrypted webhook URLs or HMAC secrets.
type ChannelResponse struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	URLDisplay  string   `json:"urlDisplay"`
	HasSecret   bool     `json:"hasSecret"`
	Events      []string `json:"events"`
	Enabled     bool     `json:"enabled"`
	MinSeverity string   `json:"minSeverity"`
	CooldownSec int32    `json:"cooldownSec"`
	CreatedAt   string   `json:"createdAt"`
	UpdatedAt   string   `json:"updatedAt"`
}

// DeliveryResponse is the REST representation of a notification delivery log.
type DeliveryResponse struct {
	ID             string  `json:"id"`
	ChannelID      *string `json:"channelId,omitempty"`
	ChannelName    string  `json:"channelName"`
	EventType      string  `json:"eventType"`
	Severity       string  `json:"severity"`
	ResourceID     *string `json:"resourceId,omitempty"`
	PayloadSummary string  `json:"payloadSummary"`
	Status         string  `json:"status"`
	HTTPStatus     *int32  `json:"httpStatus,omitempty"`
	Attempts       int32   `json:"attempts"`
	Error          *string `json:"error,omitempty"`
	DeliveredAt    string  `json:"deliveredAt"`
}

// CreateChannelInput carries fields for POST /api/notifications/channels.
type CreateChannelInput struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	URL         string   `json:"url"`
	Secret      *string  `json:"secret"`
	Events      []string `json:"events"`
	Enabled     *bool    `json:"enabled"`
	MinSeverity *string  `json:"minSeverity"`
	CooldownSec *int32   `json:"cooldownSec"`
}

// UpdateChannelInput carries partial fields for PATCH /api/notifications/channels/{id}.
type UpdateChannelInput struct {
	Name        *string  `json:"name"`
	Type        *string  `json:"type"`
	URL         *string  `json:"url"`
	Secret      *string  `json:"secret"`
	ClearSecret bool     `json:"clearSecret"`
	Events      []string `json:"events"`
	HasEvents   bool     `json:"-"`
	Enabled     *bool    `json:"enabled"`
	MinSeverity *string  `json:"minSeverity"`
	CooldownSec *int32   `json:"cooldownSec"`
}

// TestDeliveryResult is returned by POST /api/notifications/channels/{id}/test.
type TestDeliveryResult struct {
	Delivered  bool   `json:"delivered"`
	StatusCode int    `json:"statusCode"`
	Error      string `json:"error,omitempty"`
}

type deliveryJob struct {
	channel db.NotificationChannel
	event   Event
}

type cooldownKey struct {
	channelID  string
	eventType  string
	resourceID string
}

// Options configures a notifications Service.
type Options struct {
	AllowPrivateEndpoints bool
	QueueSize             int
	MaxWorkers            int
	MaxAttempts           int
	HTTPClient            *http.Client
	Resolver              netutil.HostResolver
	BackoffFn             func(attempt int) time.Duration
	Now                   func() time.Time
}

// Service manages notification channels, alerting rules, and webhook delivery.
type Service struct {
	q            *db.Queries
	crypto       *Crypto
	client       *http.Client
	allowPrivate bool
	resolver     netutil.HostResolver
	maxAttempts  int
	backoffFn    func(attempt int) time.Duration
	now          func() time.Time
	log          *slog.Logger

	queue      chan deliveryJob
	maxWorkers int

	mu       sync.Mutex
	workers  int
	closed   bool
	wg       sync.WaitGroup
	cooldown map[cooldownKey]time.Time
}

// NewService constructs a notifications Service with SSRF-safe transport defaults.
func NewService(q *db.Queries, crypto *Crypto, opts Options) *Service {
	queueSize := opts.QueueSize
	if queueSize <= 0 {
		queueSize = defaultQueueSize
	}
	maxWorkers := opts.MaxWorkers
	if maxWorkers <= 0 {
		maxWorkers = defaultMaxWorkers
	}
	maxAttempts := opts.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = defaultMaxAttempts
	}
	client := opts.HTTPClient
	if client == nil {
		baseTransport := netutil.SafeHTTPTransport(netutil.SafeDialOptions{
			AllowPrivate: opts.AllowPrivateEndpoints,
			Timeout:      10 * time.Second,
			Resolver:     opts.Resolver,
		})
		client = &http.Client{
			Timeout: defaultDeliveryTimeout,
			Transport: &netutil.SafeRedirectTransport{
				Base:         baseTransport,
				AllowPrivate: opts.AllowPrivateEndpoints,
				Resolver:     opts.Resolver,
			},
		}
	}
	backoffFn := opts.BackoffFn
	if backoffFn == nil {
		backoffFn = defaultBackoff
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return &Service{
		q:            q,
		crypto:       crypto,
		client:       client,
		allowPrivate: opts.AllowPrivateEndpoints,
		resolver:     opts.Resolver,
		maxAttempts:  maxAttempts,
		backoffFn:    backoffFn,
		now:          nowFn,
		log:          applog.With("notifications"),
		queue:        make(chan deliveryJob, queueSize),
		maxWorkers:   maxWorkers,
		cooldown:     make(map[cooldownKey]time.Time),
	}
}

func defaultBackoff(attempt int) time.Duration {
	switch attempt {
	case 1:
		return 1 * time.Second
	case 2:
		return 3 * time.Second
	default:
		return 5 * time.Second
	}
}

func sanitizeLogField(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r", ""), "\n", "")
}

// ListChannels returns all notification channels with masked URLs.
func (s *Service) ListChannels(ctx context.Context) ([]ChannelResponse, error) {
	rows, err := s.q.ListNotificationChannels(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ChannelResponse, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapChannel(row))
	}
	return out, nil
}

// CreateChannel validates, encrypts, and stores a new notification channel.
func (s *Service) CreateChannel(ctx context.Context, in CreateChannelInput) (ChannelResponse, *common.ServiceError) {
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 120 {
		return ChannelResponse{}, common.Err("Channel name must be between 1 and 120 characters", "VALIDATION_ERROR")
	}
	chType := strings.ToLower(strings.TrimSpace(in.Type))
	if !IsValidChannelType(chType) {
		return ChannelResponse{}, common.Err("Channel type must be discord, slack, or webhook", "VALIDATION_ERROR")
	}
	rawURL := strings.TrimSpace(in.URL)
	if err := s.validateTargetURL(ctx, rawURL); err != nil {
		return ChannelResponse{}, common.Err(fmt.Sprintf("Invalid webhook URL: %v", err), "VALIDATION_ERROR")
	}
	events, svcErr := normalizeEvents(in.Events)
	if svcErr != nil {
		return ChannelResponse{}, svcErr
	}
	minSeverity := string(SeverityInfo)
	if in.MinSeverity != nil && strings.TrimSpace(*in.MinSeverity) != "" {
		ms := strings.ToLower(strings.TrimSpace(*in.MinSeverity))
		if !IsValidSeverity(ms) {
			return ChannelResponse{}, common.Err("minSeverity must be info, warning, or critical", "VALIDATION_ERROR")
		}
		minSeverity = ms
	}
	cooldown := int32(defaultCooldownSec)
	if in.CooldownSec != nil {
		if *in.CooldownSec < 0 || *in.CooldownSec > maxCooldownSec {
			return ChannelResponse{}, common.Err("cooldownSec must be between 0 and 86400", "VALIDATION_ERROR")
		}
		cooldown = *in.CooldownSec
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}

	urlEnc, err := s.crypto.Encrypt(rawURL)
	if err != nil {
		s.log.Error("Failed to encrypt notification channel URL", "error", err)
		return ChannelResponse{}, common.Err("Failed to encrypt channel URL", "ENCRYPTION_ERROR")
	}
	var secretEnc *string
	if in.Secret != nil && strings.TrimSpace(*in.Secret) != "" {
		enc, err := s.crypto.Encrypt(strings.TrimSpace(*in.Secret))
		if err != nil {
			s.log.Error("Failed to encrypt notification channel secret", "error", err)
			return ChannelResponse{}, common.Err("Failed to encrypt channel secret", "ENCRYPTION_ERROR")
		}
		secretEnc = &enc
	}

	row, err := s.q.InsertNotificationChannel(ctx, db.InsertNotificationChannelParams{
		ID:              store.NewID(),
		Name:            name,
		Type:            chType,
		UrlEncrypted:    urlEnc,
		UrlDisplay:      MaskWebhookURL(rawURL),
		SecretEncrypted: secretEnc,
		Events:          events,
		Enabled:         enabled,
		MinSeverity:     minSeverity,
		CooldownSec:     cooldown,
	})
	if err != nil {
		s.log.Error("Failed to create notification channel", "error", err)
		return ChannelResponse{}, common.Err("Failed to create notification channel", "CREATE_ERROR")
	}
	return mapChannel(row), nil
}

// UpdateChannel partially updates an existing notification channel.
func (s *Service) UpdateChannel(ctx context.Context, id string, in UpdateChannelInput) (ChannelResponse, *common.ServiceError) {
	existing, err := s.q.GetNotificationChannelByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ChannelResponse{}, common.Err("Notification channel not found", "NOT_FOUND")
	}
	if err != nil {
		return ChannelResponse{}, common.Err("Failed to load notification channel", "FETCH_ERROR")
	}

	name := existing.Name
	if in.Name != nil {
		trimmed := strings.TrimSpace(*in.Name)
		if trimmed == "" || len(trimmed) > 120 {
			return ChannelResponse{}, common.Err("Channel name must be between 1 and 120 characters", "VALIDATION_ERROR")
		}
		name = trimmed
	}

	chType := existing.Type
	if in.Type != nil {
		t := strings.ToLower(strings.TrimSpace(*in.Type))
		if !IsValidChannelType(t) {
			return ChannelResponse{}, common.Err("Channel type must be discord, slack, or webhook", "VALIDATION_ERROR")
		}
		chType = t
	}

	urlEnc := existing.UrlEncrypted
	urlDisplay := existing.UrlDisplay
	if in.URL != nil {
		rawURL := strings.TrimSpace(*in.URL)
		if err := s.validateTargetURL(ctx, rawURL); err != nil {
			return ChannelResponse{}, common.Err(fmt.Sprintf("Invalid webhook URL: %v", err), "VALIDATION_ERROR")
		}
		enc, err := s.crypto.Encrypt(rawURL)
		if err != nil {
			return ChannelResponse{}, common.Err("Failed to encrypt channel URL", "ENCRYPTION_ERROR")
		}
		urlEnc = enc
		urlDisplay = MaskWebhookURL(rawURL)
	}

	secretEnc := existing.SecretEncrypted
	if in.ClearSecret {
		secretEnc = nil
	} else if in.Secret != nil {
		trimmed := strings.TrimSpace(*in.Secret)
		if trimmed == "" {
			secretEnc = nil
		} else {
			enc, err := s.crypto.Encrypt(trimmed)
			if err != nil {
				return ChannelResponse{}, common.Err("Failed to encrypt channel secret", "ENCRYPTION_ERROR")
			}
			secretEnc = &enc
		}
	}

	events := existing.Events
	if in.HasEvents {
		normalized, svcErr := normalizeEvents(in.Events)
		if svcErr != nil {
			return ChannelResponse{}, svcErr
		}
		events = normalized
	}

	enabled := existing.Enabled
	if in.Enabled != nil {
		enabled = *in.Enabled
	}

	minSeverity := existing.MinSeverity
	if in.MinSeverity != nil {
		ms := strings.ToLower(strings.TrimSpace(*in.MinSeverity))
		if !IsValidSeverity(ms) {
			return ChannelResponse{}, common.Err("minSeverity must be info, warning, or critical", "VALIDATION_ERROR")
		}
		minSeverity = ms
	}

	cooldown := existing.CooldownSec
	if in.CooldownSec != nil {
		if *in.CooldownSec < 0 || *in.CooldownSec > maxCooldownSec {
			return ChannelResponse{}, common.Err("cooldownSec must be between 0 and 86400", "VALIDATION_ERROR")
		}
		cooldown = *in.CooldownSec
	}

	updated, err := s.q.UpdateNotificationChannel(ctx, db.UpdateNotificationChannelParams{
		ID:              existing.ID,
		Name:            name,
		Type:            chType,
		UrlEncrypted:    urlEnc,
		UrlDisplay:      urlDisplay,
		SecretEncrypted: secretEnc,
		Events:          events,
		Enabled:         enabled,
		MinSeverity:     minSeverity,
		CooldownSec:     cooldown,
	})
	if err != nil {
		return ChannelResponse{}, common.Err("Failed to update notification channel", "UPDATE_ERROR")
	}
	return mapChannel(updated), nil
}

// DeleteChannel deletes a notification channel by ID.
func (s *Service) DeleteChannel(ctx context.Context, id string) *common.ServiceError {
	n, err := s.q.DeleteNotificationChannel(ctx, id)
	if err != nil {
		return common.Err("Failed to delete notification channel", "DELETE_ERROR")
	}
	if n == 0 {
		return common.Err("Notification channel not found", "NOT_FOUND")
	}
	return nil
}

// TestChannel sends a synchronous test notification to channel id, bypassing
// deduplication cooldown and recording the result in notification_deliveries.
func (s *Service) TestChannel(ctx context.Context, id string) (TestDeliveryResult, *common.ServiceError) {
	ch, err := s.q.GetNotificationChannelByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return TestDeliveryResult{}, common.Err("Notification channel not found", "NOT_FOUND")
	}
	if err != nil {
		return TestDeliveryResult{}, common.Err("Failed to load notification channel", "FETCH_ERROR")
	}
	ev := Event{
		Type:         EventTestPing,
		Severity:     SeverityInfo,
		Title:        "Aelion Cloud Test Notification",
		Message:      fmt.Sprintf("Test delivery for notification channel %q succeeded.", ch.Name),
		ResourceType: "notification_channel",
		ResourceID:   ch.ID,
		Timestamp:    s.now().UTC(),
	}
	res := s.deliver(ctx, ch, ev, 1)
	return res, nil
}

// ListDeliveries returns the most recent notification deliveries (capped to 500).
func (s *Service) ListDeliveries(ctx context.Context, limit int32) ([]DeliveryResponse, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > deliveryRingLimit {
		limit = deliveryRingLimit
	}
	rows, err := s.q.ListNotificationDeliveries(ctx, limit)
	if err != nil {
		return nil, err
	}
	out := make([]DeliveryResponse, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapDelivery(r))
	}
	return out, nil
}

// Emit matches ev against enabled notification channels, applies per-channel
// deduplication cooldowns, and enqueues matching deliveries onto the bounded
// async worker pool.
func (s *Service) Emit(ctx context.Context, ev Event) {
	if s == nil || s.q == nil || ev.Type == "" {
		return
	}
	if ev.Timestamp.IsZero() {
		ev.Timestamp = s.now().UTC()
	}
	if ev.Severity == "" {
		ev.Severity = SeverityInfo
	}

	channels, err := s.q.ListEnabledNotificationChannels(ctx)
	if err != nil {
		s.log.Error("Failed to list enabled notification channels", "event", sanitizeLogField(ev.Type), "error", err)
		return
	}
	for _, ch := range channels {
		if !ChannelMatchesEvent(ch.Events, ch.MinSeverity, ev) {
			continue
		}
		if !s.allowByCooldown(ch.ID, ev.Type, ev.ResourceID, time.Duration(ch.CooldownSec)*time.Second) {
			continue
		}
		s.enqueue(deliveryJob{channel: ch, event: ev})
	}
}

// Close stops accepting new async deliveries and waits for in-flight workers.
func (s *Service) Close(ctx context.Context) error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()

	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	if ctx == nil {
		<-done
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Service) enqueue(job deliveryJob) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	select {
	case s.queue <- job:
	default:
		s.mu.Unlock()
		s.log.Warn("Notification queue full; dropping alert",
			"channelId", sanitizeLogField(job.channel.ID),
			"event", sanitizeLogField(job.event.Type))
		return
	}
	if s.workers < s.maxWorkers {
		s.workers++
		s.wg.Add(1)
		go s.worker()
	}
	s.mu.Unlock()
}

func (s *Service) worker() {
	defer s.wg.Done()
	for {
		s.mu.Lock()
		select {
		case job := <-s.queue:
			s.mu.Unlock()
			s.runJob(job)
		default:
			s.workers--
			s.mu.Unlock()
			return
		}
	}
}

func (s *Service) runJob(job deliveryJob) {
	defer func() {
		if r := recover(); r != nil {
			s.log.Error("Notification delivery panicked", "panic", r, "channelId", sanitizeLogField(job.channel.ID))
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(s.maxAttempts)*defaultDeliveryTimeout+15*time.Second)
	defer cancel()
	s.deliver(ctx, job.channel, job.event, s.maxAttempts)
}

func (s *Service) deliver(ctx context.Context, ch db.NotificationChannel, ev Event, maxAttempts int) TestDeliveryResult {
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	deliveryID := store.NewID()
	targetURL, err := s.crypto.Decrypt(ch.UrlEncrypted)
	if err != nil {
		errMsg := "failed to decrypt webhook URL"
		s.recordDelivery(ctx, ch, ev, deliveryID, "failed", 0, 1, errMsg)
		return TestDeliveryResult{Delivered: false, Error: errMsg}
	}
	if err := s.validateTargetURL(ctx, targetURL); err != nil {
		errMsg := fmt.Sprintf("blocked webhook URL: %v", err)
		s.recordDelivery(ctx, ch, ev, deliveryID, "failed", 0, 1, errMsg)
		return TestDeliveryResult{Delivered: false, Error: errMsg}
	}

	var hmacSecret string
	if ch.SecretEncrypted != nil && *ch.SecretEncrypted != "" {
		dec, err := s.crypto.Decrypt(*ch.SecretEncrypted)
		if err != nil {
			errMsg := "failed to decrypt webhook signing secret"
			s.recordDelivery(ctx, ch, ev, deliveryID, "failed", 0, 1, errMsg)
			return TestDeliveryResult{Delivered: false, Error: errMsg}
		}
		hmacSecret = dec
	}

	body, err := FormatPayload(ChannelType(ch.Type), deliveryID, ev)
	if err != nil {
		errMsg := fmt.Sprintf("format payload: %v", err)
		s.recordDelivery(ctx, ch, ev, deliveryID, "failed", 0, 1, errMsg)
		return TestDeliveryResult{Delivered: false, Error: errMsg}
	}

	var (
		lastStatus int
		lastErr    string
		attempts   int
	)
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		attempts = attempt
		statusCode, sendErr := s.sendOnce(ctx, targetURL, body, ch.Type, deliveryID, ev.Type, hmacSecret)
		lastStatus = statusCode
		if sendErr == nil && statusCode >= 200 && statusCode < 300 {
			s.recordDelivery(ctx, ch, ev, deliveryID, "delivered", statusCode, attempts, "")
			return TestDeliveryResult{Delivered: true, StatusCode: statusCode}
		}
		if sendErr != nil {
			lastErr = sendErr.Error()
		} else {
			lastErr = fmt.Sprintf("remote returned HTTP %d", statusCode)
		}
		// Do not retry non-429 4xx client errors.
		if sendErr == nil && statusCode >= 400 && statusCode < 500 && statusCode != http.StatusTooManyRequests {
			break
		}
		if attempt < maxAttempts {
			delay := s.backoffFn(attempt)
			if delay > 0 {
				timer := time.NewTimer(delay)
				select {
				case <-ctx.Done():
					timer.Stop()
					lastErr = ctx.Err().Error()
					attempt = maxAttempts
				case <-timer.C:
				}
			}
		}
	}

	s.recordDelivery(ctx, ch, ev, deliveryID, "failed", lastStatus, attempts, lastErr)
	return TestDeliveryResult{Delivered: false, StatusCode: lastStatus, Error: lastErr}
}

func (s *Service) sendOnce(ctx context.Context, targetURL string, body []byte, chType, deliveryID, eventType, hmacSecret string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Aelion-Cloud-Webhook/1.0")
	req.Header.Set("X-Aelion-Event", eventType)
	req.Header.Set("X-Aelion-Delivery-Id", deliveryID)
	if hmacSecret != "" && ChannelType(chType) == ChannelWebhook {
		req.Header.Set("X-Aelion-Signature-256", SignPayload(hmacSecret, body))
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode, nil
}

func (s *Service) recordDelivery(ctx context.Context, ch db.NotificationChannel, ev Event, deliveryID, status string, httpStatus, attempts int, errMsg string) {
	if s.q == nil {
		return
	}
	var chID *string
	if ch.ID != "" {
		id := ch.ID
		chID = &id
	}
	var resID *string
	if ev.ResourceID != "" {
		id := ev.ResourceID
		resID = &id
	}
	var statusPtr *int32
	if httpStatus > 0 {
		code := int32(httpStatus)
		statusPtr = &code
	}
	var errPtr *string
	if errMsg != "" {
		trimmed := truncateText(errMsg, 512)
		errPtr = &trimmed
	}
	summary := truncateText(strings.TrimSpace(ev.Title+": "+ev.Message), 256)
	_, err := s.q.InsertNotificationDelivery(ctx, db.InsertNotificationDeliveryParams{
		ID:             deliveryID,
		ChannelID:      chID,
		ChannelName:    ch.Name,
		EventType:      ev.Type,
		Severity:       string(ev.Severity),
		ResourceID:     resID,
		PayloadSummary: summary,
		Status:         status,
		HttpStatus:     statusPtr,
		Attempts:       int32(attempts),
		Error:          errPtr,
		DeliveredAt:    s.now().UTC(),
	})
	if err != nil {
		s.log.Warn("Failed to record notification delivery", "error", err)
		return
	}
	if _, err := s.q.PruneNotificationDeliveries(ctx, deliveryRingLimit); err != nil {
		s.log.Warn("Failed to prune notification deliveries", "error", err)
	}
}

func (s *Service) allowByCooldown(channelID, eventType, resourceID string, cooldown time.Duration) bool {
	if cooldown <= 0 {
		return true
	}
	now := s.now()
	key := cooldownKey{channelID: channelID, eventType: eventType, resourceID: resourceID}
	s.mu.Lock()
	defer s.mu.Unlock()
	if last, ok := s.cooldown[key]; ok && now.Sub(last) < cooldown {
		return false
	}
	if len(s.cooldown) >= maxCooldownEntries {
		cutoff := now.Add(-time.Duration(maxCooldownSec) * time.Second)
		for k, ts := range s.cooldown {
			if ts.Before(cutoff) {
				delete(s.cooldown, k)
			}
		}
		if len(s.cooldown) >= maxCooldownEntries {
			clear(s.cooldown)
		}
	}
	s.cooldown[key] = now
	return true
}

func (s *Service) validateTargetURL(ctx context.Context, raw string) error {
	if strings.TrimSpace(raw) == "" {
		return errors.New("URL is required")
	}
	if s.resolver != nil {
		return validateURLWithResolver(ctx, raw, s.allowPrivate, s.resolver)
	}
	_, err := netutil.ValidateHTTPURL(raw, s.allowPrivate)
	return err
}

func validateURLWithResolver(ctx context.Context, raw string, allowPrivate bool, resolver netutil.HostResolver) error {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "http://") && !strings.HasPrefix(trimmed, "https://") {
		return errors.New("URL must use http or https scheme")
	}
	host := trimmed[strings.Index(trimmed, "://")+3:]
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	if i := strings.LastIndex(host, "@"); i >= 0 {
		host = host[i+1:]
	}
	if strings.HasPrefix(host, "[") {
		if end := strings.Index(host, "]"); end >= 0 {
			host = host[1:end]
		}
	} else if idx := strings.LastIndex(host, ":"); idx >= 0 {
		host = host[:idx]
	}
	if host == "" {
		return errors.New("URL has empty host")
	}
	return netutil.ValidateHostWithResolver(ctx, host, allowPrivate, resolver)
}

func normalizeEvents(events []string) ([]string, *common.ServiceError) {
	if len(events) == 0 {
		return []string{"*"}, nil
	}
	seen := make(map[string]struct{}, len(events))
	out := make([]string, 0, len(events))
	for _, raw := range events {
		e := strings.TrimSpace(raw)
		if e == "" {
			continue
		}
		if !IsValidEventType(e) {
			return nil, common.Err(fmt.Sprintf("Unsupported notification event %q", e), "VALIDATION_ERROR")
		}
		if _, dup := seen[e]; dup {
			continue
		}
		seen[e] = struct{}{}
		out = append(out, e)
	}
	if len(out) == 0 {
		return []string{"*"}, nil
	}
	return out, nil
}

func mapChannel(row db.NotificationChannel) ChannelResponse {
	events := row.Events
	if events == nil {
		events = []string{}
	}
	display := row.UrlDisplay
	if display == "" {
		display = "https://••••"
	}
	return ChannelResponse{
		ID:          row.ID,
		Name:        row.Name,
		Type:        row.Type,
		URLDisplay:  display,
		HasSecret:   row.SecretEncrypted != nil && *row.SecretEncrypted != "",
		Events:      events,
		Enabled:     row.Enabled,
		MinSeverity: row.MinSeverity,
		CooldownSec: row.CooldownSec,
		CreatedAt:   row.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:   row.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func mapDelivery(row db.NotificationDelivery) DeliveryResponse {
	return DeliveryResponse{
		ID:             row.ID,
		ChannelID:      row.ChannelID,
		ChannelName:    row.ChannelName,
		EventType:      row.EventType,
		Severity:       row.Severity,
		ResourceID:     row.ResourceID,
		PayloadSummary: row.PayloadSummary,
		Status:         row.Status,
		HTTPStatus:     row.HttpStatus,
		Attempts:       row.Attempts,
		Error:          row.Error,
		DeliveredAt:    row.DeliveredAt.UTC().Format(time.RFC3339),
	}
}
