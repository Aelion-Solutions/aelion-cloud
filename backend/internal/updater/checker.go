package updater

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	pkgupdater "github.com/Aelion-Solutions/aelion-cloud/pkg/updater"
)

const DefaultStatusCacheTTL = 1 * time.Hour

// NodeUpdateStatus reports version status for a single daemon node.
type NodeUpdateStatus struct {
	NodeID          string `json:"nodeId"`
	NodeName        string `json:"nodeName"`
	Status          string `json:"status"`
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion"`
	UpdateAvailable bool   `json:"updateAvailable"`
}

// UpdateStatus is the JSON response shape returned by GET /api/system/update-status.
type UpdateStatus struct {
	CurrentVersion  string             `json:"currentVersion"`
	LatestVersion   string             `json:"latestVersion"`
	Channel         string             `json:"channel"`
	UpdateAvailable bool               `json:"updateAvailable"`
	ReleaseURL      string             `json:"releaseUrl"`
	CheckedAt       string             `json:"checkedAt"`
	Nodes           []NodeUpdateStatus `json:"nodes"`
}

// StatusCheckerConfig configures the read-only update status checker.
type StatusCheckerConfig struct {
	CurrentVersion string
	DefaultChannel Channel
	Repo           string
	APIBaseURL     string
	CacheTTL       time.Duration
	HTTPClient     *http.Client
	Now            func() time.Time
}

type cachedEntry struct {
	status    UpdateStatus
	expiresAt time.Time
}

// StatusChecker checks GitHub Releases with an in-memory TTL cache and graceful
// offline degradation. It is strictly read-only and never mutates the host.
type StatusChecker struct {
	currentVersion    string
	defaultChannel    Channel
	repo              string
	apiBaseURL        string
	cacheTTL          time.Duration
	httpClient        *http.Client
	now               func() time.Time
	allowTestLoopback bool

	mu    sync.Mutex
	cache map[Channel]cachedEntry
}

// NewStatusChecker builds a thread-safe cached update checker.
func NewStatusChecker(cfg StatusCheckerConfig) *StatusChecker {
	ch := cfg.DefaultChannel
	if ch == "" {
		ch = pkgupdater.DetectChannel(cfg.CurrentVersion)
	}
	ttl := cfg.CacheTTL
	if ttl <= 0 {
		ttl = DefaultStatusCacheTTL
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return &StatusChecker{
		currentVersion:    strings.TrimSpace(cfg.CurrentVersion),
		defaultChannel:    ch,
		repo:              pkgupdater.FirstNonEmpty(cfg.Repo, pkgupdater.DefaultRepo),
		apiBaseURL:        pkgupdater.FirstNonEmpty(cfg.APIBaseURL, pkgupdater.DefaultAPIBaseURL),
		cacheTTL:          ttl,
		httpClient:        client,
		now:               nowFn,
		allowTestLoopback: testing.Testing() && strings.TrimSpace(cfg.APIBaseURL) != "",
		cache:             make(map[Channel]cachedEntry),
	}
}

// DefaultChannel returns the checker's configured default release channel.
func (c *StatusChecker) DefaultChannel() Channel {
	return c.defaultChannel
}

// Check returns the cached or freshly fetched UpdateStatus for channel.
// If GitHub cannot be reached, it degrades gracefully by returning the last
// cached entry if available or an offline status with updateAvailable=false.
func (c *StatusChecker) Check(ctx context.Context, channel Channel) UpdateStatus {
	if channel == "" {
		channel = c.defaultChannel
	}
	now := c.now().UTC()

	c.mu.Lock()
	entry, hasCached := c.cache[channel]
	if hasCached && now.Before(entry.expiresAt) {
		c.mu.Unlock()
		return entry.status
	}
	c.mu.Unlock()

	releases, err := pkgupdater.FetchReleasesWithOptions(ctx, pkgupdater.Options{
		HTTPClient:            c.httpClient,
		APIBaseURL:            c.apiBaseURL,
		Repo:                  c.repo,
		AllowInsecureLoopback: c.allowTestLoopback,
	})
	if err != nil {
		return c.degradedStatus(channel, now, hasCached, entry.status)
	}

	rel, err := pkgupdater.SelectReleaseForChannel(releases, channel)
	if err != nil {
		return c.degradedStatus(channel, now, hasCached, entry.status)
	}

	status := UpdateStatus{
		CurrentVersion:  c.currentVersion,
		LatestVersion:   rel.TagName,
		Channel:         string(channel),
		UpdateAvailable: pkgupdater.IsNewer(c.currentVersion, rel.TagName),
		ReleaseURL:      rel.HTMLURL,
		CheckedAt:       now.Format(time.RFC3339),
	}

	c.mu.Lock()
	c.cache[channel] = cachedEntry{
		status:    status,
		expiresAt: now.Add(c.cacheTTL),
	}
	c.mu.Unlock()
	return status
}

func (c *StatusChecker) degradedStatus(channel Channel, now time.Time, hasCached bool, prev UpdateStatus) UpdateStatus {
	if hasCached && prev.LatestVersion != "" {
		return prev
	}
	return UpdateStatus{
		CurrentVersion:  c.currentVersion,
		LatestVersion:   "",
		Channel:         string(channel),
		UpdateAvailable: false,
		ReleaseURL:      "",
		CheckedAt:       now.Format(time.RFC3339),
	}
}
