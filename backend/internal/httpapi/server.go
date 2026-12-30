// Package httpapi builds the panel HTTP server: REST under /api/*,
// panel + daemon Connect-RPC under /rpc, static uploads, and the embedded UI.
package httpapi

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/compress"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/ui"
)

const (
	defaultAPIBodyLimit       int64 = 4 << 20                // 4 MiB for standard JSON/form routes
	contentEditBodyLimit      int64 = 16 << 20               // 16 MiB for avatars and file text edits
	backupRestoreBodyLimit    int64 = 64 << 20               // 64 MiB for panel JSON backup restores
	serverUploadBodyLimit     int64 = 528 << 20              // 512 MiB upload + multipart framing overhead
	templateUploadBodyLimit   int64 = (5 << 30) + (32 << 20) // 5 GiB max template + multipart overhead
	maxErrorEnvelopeWrapBytes int   = 64 << 10               // 64 KiB cap for JSON error envelope enrichment
	standardAPITimeout              = 120 * time.Second
	rpcRateLimitWindow              = time.Minute
	rpcRateLimitMaxRequests         = 600
	rpcRateLimitMaxEntries          = 4096
)

// Deps carries everything route modules need. Fields are added per phase.
type Deps struct {
	Config *config.Config

	// Mounts contributed by other packages (panel RPC handler, route modules).
	// Each entry is mounted at its pattern on the root router.
	Mounts map[string]http.Handler

	// APIRoutes registers /api/* subrouters (filled in by route packages).
	APIRoutes []func(r chi.Router)

	// UI serves the embedded dashboard for unmatched non-API paths.
	// Nil when SERVE_UI=false (no embedded dashboard).
	UI http.Handler
}

// NewRouter assembles the chi router with the shared middleware chain.
func NewRouter(d *Deps) http.Handler {
	logger := applog.With("http")
	r := chi.NewRouter()

	trustedNets, err := config.ParseTrustedProxies(d.Config.Server.TrustedProxies)
	if err != nil {
		logger.Warn("Invalid TRUSTED_PROXIES configuration; defaulting trusted proxy peers to loopback", "error", err)
		trustedNets = nil
	}
	if d.Config.Server.TrustProxy && len(trustedNets) == 0 {
		logger.Warn("TRUST_PROXY=true without explicit TRUSTED_PROXIES; defaulting trusted proxy peers to loopback (127.0.0.1/8, ::1/128)")
		trustedNets = defaultLoopbackProxyNets()
	}

	if uiHandler, ok := d.UI.(*ui.Handler); ok {
		uiHandler.SetTrustProxy(d.Config.Server.TrustProxy)
	}

	r.Use(middleware.RequestID)
	r.Use(requestIDHeaderMiddleware)
	r.Use(trustedProxyMiddleware(d.Config.Server.TrustProxy, trustedNets))
	r.Use(securityHeadersMiddleware(d.Config.Server.TrustProxy))
	r.Use(requestLogger(logger))
	r.Use(jsonRecoverer(logger))
	r.Use(cors.Handler(buildCORSOptions(d.Config.CORS, logger)))

	rpcGuard := newRPCGuardMiddleware(defaultAPIBodyLimit, rpcRateLimitMaxRequests, rpcRateLimitWindow)
	for pattern, h := range d.Mounts {
		if pattern == "/rpc" || strings.HasPrefix(pattern, "/rpc/") {
			r.Mount(pattern, rpcGuard(h))
			continue
		}
		r.Mount(pattern, h)
	}

	r.Route("/api", func(api chi.Router) {
		api.Use(compress.JSON(skipCompression))
		api.Use(errorRequestIDMiddleware)
		api.Use(apiBodyLimitMiddleware)
		api.Use(apiTimeoutMiddleware)
		api.NotFound(func(w http.ResponseWriter, req *http.Request) {
			writeJSONError(w, req, http.StatusNotFound, "NOT_FOUND", "Endpoint not found")
		})
		api.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
			writeJSONError(w, req, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed")
		})
		for _, register := range d.APIRoutes {
			register(api)
		}
	})

	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		if isAPIPath(req.URL.Path) || isMetricsPath(req.URL.Path) || d.UI == nil {
			writeJSONError(w, req, http.StatusNotFound, "NOT_FOUND", "Endpoint not found")
			return
		}
		d.UI.ServeHTTP(w, req)
	})
	return r
}

// skipCompression leaves out answers that carry login tokens next to request
// data (their compressed size could give a token away) and the template files
// daemons download.
func skipCompression(r *http.Request) bool {
	p := r.URL.Path
	return strings.HasPrefix(p, "/api/auth/") || strings.HasPrefix(p, "/api/setup/") ||
		strings.HasPrefix(p, "/api/daemon/")
}

func isAPIPath(p string) bool {
	return p == "/api" || strings.HasPrefix(p, "/api/")
}

func isMetricsPath(p string) bool {
	return p == "/metrics" || strings.HasPrefix(p, "/metrics/")
}

func requestIDHeaderMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if reqID := middleware.GetReqID(r.Context()); reqID != "" {
			w.Header().Set("X-Request-Id", reqID)
		}
		next.ServeHTTP(w, r)
	})
}

func securityHeadersMiddleware(trustProxy bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
			h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), interest-cohort=()")
			if isSecureTransport(r, trustProxy) {
				h.Set("Strict-Transport-Security", ui.StrictTransportSecurityValue)
			}
			next.ServeHTTP(w, r)
		})
	}
}

func isSecureTransport(r *http.Request, trustProxy bool) bool {
	if r == nil {
		return false
	}
	if r.TLS != nil {
		return true
	}
	if !trustProxy {
		return false
	}
	proto := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0])
	return strings.EqualFold(proto, "https")
}

// trustedProxyMiddleware resolves client IP safely and strips spoofed
// forwarding headers whenever the peer is not an authorized reverse proxy.
func trustedProxyMiddleware(trustProxy bool, trustedNets []*net.IPNet) func(http.Handler) http.Handler {
	if trustProxy && len(trustedNets) == 0 {
		trustedNets = defaultLoopbackProxyNets()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !trustProxy {
				stripForwardedHeaders(r)
				next.ServeHTTP(w, r)
				return
			}
			if !peerInTrustedNets(r.RemoteAddr, trustedNets) {
				stripForwardedHeaders(r)
				next.ServeHTTP(w, r)
				return
			}
			sanitizeForwardedProto(r)
			if resolved := resolveClientIPFromHeaders(r, trustedNets); resolved != "" {
				r.RemoteAddr = resolved
			}
			next.ServeHTTP(w, r)
		})
	}
}

func defaultLoopbackProxyNets() []*net.IPNet {
	nets, err := config.ParseTrustedProxies([]string{"127.0.0.1/8", "::1/128"})
	if err != nil {
		panic(err)
	}
	return nets
}

// buildCORSOptions constructs a safe go-chi/cors configuration that never emits
// Access-Control-Allow-Origin: * alongside Access-Control-Allow-Credentials: true
// and never silently widens an empty origin list into a wildcard.
func buildCORSOptions(cfg config.CORS, logger *slog.Logger) cors.Options {
	opts := cors.Options{
		AllowedMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders: []string{
			"Accept", "Authorization", "Content-Type",
			"X-API-Key", "X-CSRF-Token", "X-Request-Id",
			"Idempotency-Key", "X-Setup-Token",
			"Connect-Protocol-Version", "Connect-Timeout-Ms",
			"Mcp-Protocol-Version", "Mcp-Session-Id",
		},
		ExposedHeaders: []string{
			"X-Request-Id", "Retry-After",
			"X-RateLimit-Limit", "X-RateLimit-Remaining", "X-RateLimit-Reset",
			"Mcp-Session-Id", "Content-Disposition",
		},
		MaxAge: 600,
	}

	explicit := make([]string, 0, len(cfg.Origins))
	hasWildcard := false
	for _, raw := range cfg.Origins {
		origin := strings.TrimSpace(raw)
		if origin == "" {
			continue
		}
		if origin == "*" {
			hasWildcard = true
			continue
		}
		explicit = append(explicit, origin)
	}

	if cfg.Credentials {
		if hasWildcard && logger != nil {
			logger.Warn("CORS wildcard '*' is incompatible with AllowCredentials=true; ignoring wildcard origin")
		}
		if len(explicit) == 0 {
			// Deny all cross-origin requests rather than letting go-chi/cors
			// default an empty AllowedOrigins list to "*".
			opts.AllowOriginFunc = func(*http.Request, string) bool { return false }
			opts.AllowCredentials = false
			return opts
		}
		opts.AllowedOrigins = explicit
		opts.AllowCredentials = true
		return opts
	}

	if hasWildcard {
		opts.AllowedOrigins = []string{"*"}
		opts.AllowCredentials = false
		return opts
	}
	if len(explicit) == 0 {
		opts.AllowOriginFunc = func(*http.Request, string) bool { return false }
		opts.AllowCredentials = false
		return opts
	}
	opts.AllowedOrigins = explicit
	opts.AllowCredentials = false
	return opts
}

func stripForwardedHeaders(r *http.Request) {
	r.Header.Del("X-Forwarded-For")
	r.Header.Del("X-Forwarded-Proto")
	r.Header.Del("X-Forwarded-Host")
	r.Header.Del("X-Real-IP")
	r.Header.Del("True-Client-IP")
}

func sanitizeForwardedProto(r *http.Request) {
	raw := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto"))
	if raw == "" {
		return
	}
	first := strings.ToLower(strings.TrimSpace(strings.Split(raw, ",")[0]))
	if first == "http" || first == "https" {
		r.Header.Set("X-Forwarded-Proto", first)
		return
	}
	r.Header.Del("X-Forwarded-Proto")
}

func peerInTrustedNets(remoteAddr string, trustedNets []*net.IPNet) bool {
	ip := parseIPFromAddr(remoteAddr)
	if ip == nil {
		return false
	}
	for _, n := range trustedNets {
		if n != nil && n.Contains(ip) {
			return true
		}
	}
	return false
}

func resolveClientIPFromHeaders(r *http.Request, trustedNets []*net.IPNet) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		var fallback string
		for i := len(parts) - 1; i >= 0; i-- {
			ip := parseIPFromAddr(parts[i])
			if ip == nil {
				continue
			}
			if fallback == "" {
				fallback = ip.String()
			}
			if len(trustedNets) == 0 || !ipMatchesAnyNet(ip, trustedNets) {
				return ip.String()
			}
		}
		if fallback != "" {
			return fallback
		}
	}
	if realIP := parseIPFromAddr(r.Header.Get("X-Real-IP")); realIP != nil {
		return realIP.String()
	}
	return ""
}

func parseIPFromAddr(raw string) net.IP {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	if host, _, err := net.SplitHostPort(s); err == nil {
		s = host
	}
	s = strings.TrimPrefix(strings.TrimSuffix(s, "]"), "[")
	return net.ParseIP(s)
}

func ipMatchesAnyNet(ip net.IP, nets []*net.IPNet) bool {
	for _, n := range nets {
		if n != nil && n.Contains(ip) {
			return true
		}
	}
	return false
}

func apiBodyLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil && r.Body != http.NoBody {
			limit := bodyLimitForAPIRequest(r)
			r.Body = http.MaxBytesReader(w, r.Body, limit)
		}
		next.ServeHTTP(w, r)
	})
}

func bodyLimitForAPIRequest(r *http.Request) int64 {
	p := r.URL.Path
	if r.Method == http.MethodPost {
		if strings.HasPrefix(p, "/api/templates/") && (strings.HasSuffix(p, "/files") || strings.HasSuffix(p, "/files/extract-zip")) {
			return templateUploadBodyLimit
		}
		if strings.HasPrefix(p, "/api/servers/") && (strings.HasSuffix(p, "/files") || strings.HasSuffix(p, "/files/extract-zip")) {
			return serverUploadBodyLimit
		}
		if p == "/api/backup/restore" || p == "/api/backup/validate" {
			return backupRestoreBodyLimit
		}
		if strings.HasPrefix(p, "/api/users/") && strings.HasSuffix(p, "/avatar") {
			return contentEditBodyLimit
		}
	}
	if r.Method == http.MethodPut && strings.HasSuffix(p, "/content") &&
		(strings.HasPrefix(p, "/api/servers/") || strings.HasPrefix(p, "/api/templates/")) {
		return contentEditBodyLimit
	}
	return defaultAPIBodyLimit
}

func apiTimeoutMiddleware(next http.Handler) http.Handler {
	timed := middleware.Timeout(standardAPITimeout)(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isLongTransferPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		timed.ServeHTTP(w, r)
	})
}

func isLongTransferPath(p string) bool {
	if strings.HasPrefix(p, "/api/daemon/templates/") || strings.HasPrefix(p, "/api/backup/") {
		return true
	}
	if strings.HasPrefix(p, "/api/servers/") && (strings.Contains(p, "/files") || strings.Contains(p, "/backups") || strings.HasSuffix(p, "/change-version")) {
		return true
	}
	if strings.HasPrefix(p, "/api/templates/") && strings.Contains(p, "/files") {
		return true
	}
	if strings.HasPrefix(p, "/api/nodes/") && (strings.HasSuffix(p, "/drain") || strings.HasSuffix(p, "/update")) {
		return true
	}
	if p == "/api/system/update" || (strings.HasPrefix(p, "/api/plugins/custom/") && strings.HasSuffix(p, "/sync-group")) {
		return true
	}
	return false
}

type rpcIPWindow struct {
	count   int
	resetAt time.Time
}

// newRPCGuardMiddleware applies per-IP rate limiting and a request body size
// cap to /rpc requests without interfering with the bidirectional daemon
// Session stream.
func newRPCGuardMiddleware(maxBodyBytes int64, maxReq int, window time.Duration) func(http.Handler) http.Handler {
	var mu sync.Mutex
	buckets := make(map[string]*rpcIPWindow)

	allowIP := func(ip string) bool {
		if maxReq <= 0 || window <= 0 {
			return true
		}
		now := time.Now()
		mu.Lock()
		defer mu.Unlock()
		if len(buckets) >= rpcRateLimitMaxEntries {
			for k, b := range buckets {
				if !now.Before(b.resetAt) {
					delete(buckets, k)
				}
			}
			if len(buckets) >= rpcRateLimitMaxEntries {
				clear(buckets)
			}
		}
		b, ok := buckets[ip]
		if !ok || !now.Before(b.resetAt) {
			buckets[ip] = &rpcIPWindow{count: 1, resetAt: now.Add(window)}
			return true
		}
		if b.count >= maxReq {
			return false
		}
		b.count++
		return true
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := r.RemoteAddr
			if parsed := parseIPFromAddr(r.RemoteAddr); parsed != nil {
				ip = parsed.String()
			}
			if !allowIP(ip) {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"code":"resource_exhausted","message":"rate limit exceeded"}` + "\n"))
				return
			}
			// Cap request body size on all unary and server-streaming Connect-RPC
			// endpoints; leave only the bidirectional DaemonService/Session stream
			// unbounded in total lifetime bytes.
			if maxBodyBytes > 0 && r.Body != nil && r.Body != http.NoBody && !isBidiRPCStreamPath(r.URL.Path) {
				if r.ContentLength > maxBodyBytes {
					w.Header().Set("Content-Type", "application/json; charset=utf-8")
					w.WriteHeader(http.StatusRequestEntityTooLarge)
					_, _ = w.Write([]byte(`{"code":"resource_exhausted","message":"request body exceeds maximum allowed size"}` + "\n"))
					return
				}
				r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
			}
			next.ServeHTTP(w, r)
		})
	}
}

func isBidiRPCStreamPath(p string) bool {
	return strings.HasSuffix(p, "/aelion.cloud.v2.DaemonService/Session")
}

type jsonErrorBody struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"requestId,omitempty"`
}

type jsonErrorEnvelope struct {
	Success bool          `json:"success"`
	Error   jsonErrorBody `json:"error"`
}

func writeJSONError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	reqID := middleware.GetReqID(r.Context())
	if reqID != "" {
		w.Header().Set("X-Request-Id", reqID)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(jsonErrorEnvelope{
		Success: false,
		Error: jsonErrorBody{
			Code:      code,
			Message:   message,
			RequestID: reqID,
		},
	})
}

type errorEnvelopeWriter struct {
	http.ResponseWriter
	reqID       string
	status      int
	wroteHeader bool
	capture     bool
	buf         bytes.Buffer
}

func (w *errorEnvelopeWriter) WriteHeader(code int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	w.status = code
	ct := strings.ToLower(w.Header().Get("Content-Type"))
	if w.reqID != "" && code >= http.StatusBadRequest && strings.HasPrefix(ct, "application/json") {
		w.capture = true
		return
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *errorEnvelopeWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if w.capture {
		if w.buf.Len()+len(p) <= maxErrorEnvelopeWrapBytes {
			return w.buf.Write(p)
		}
		w.capture = false
		w.ResponseWriter.WriteHeader(w.status)
		if w.buf.Len() > 0 {
			_, _ = w.ResponseWriter.Write(w.buf.Bytes())
			w.buf.Reset()
		}
	}
	return w.ResponseWriter.Write(p)
}

func (w *errorEnvelopeWriter) Flush() {
	if w.capture {
		w.finish()
	}
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *errorEnvelopeWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *errorEnvelopeWriter) finish() {
	if !w.capture {
		return
	}
	w.capture = false
	payload := enrichErrorEnvelopeWithRequestID(w.buf.Bytes(), w.reqID)
	w.Header().Del("Content-Length")
	w.ResponseWriter.WriteHeader(w.status)
	_, _ = w.ResponseWriter.Write(payload)
}

func enrichErrorEnvelopeWithRequestID(raw []byte, reqID string) []byte {
	if reqID == "" || len(raw) == 0 {
		return raw
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return raw
	}
	success, ok := decoded["success"].(bool)
	if !ok || success {
		return raw
	}
	errObj, ok := decoded["error"].(map[string]any)
	if !ok {
		return raw
	}
	if _, exists := errObj["requestId"]; !exists {
		errObj["requestId"] = reqID
	}
	out, err := json.Marshal(struct {
		Success bool           `json:"success"`
		Error   map[string]any `json:"error"`
	}{
		Success: false,
		Error:   errObj,
	})
	if err != nil {
		return raw
	}
	return append(out, '\n')
}

func errorRequestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ew := &errorEnvelopeWriter{
			ResponseWriter: w,
			reqID:          middleware.GetReqID(r.Context()),
		}
		defer ew.finish()
		next.ServeHTTP(ew, r)
	})
}

func jsonRecoverer(logger interface {
	Error(msg string, args ...any)
}) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			defer func() {
				rvr := recover()
				if rvr == nil {
					return
				}
				if rvr == http.ErrAbortHandler {
					panic(rvr)
				}
				logger.Error("panic recovered",
					"method", r.Method,
					"path", r.URL.Path,
					"request_id", middleware.GetReqID(r.Context()),
					"panic", rvr,
					"stack", string(debug.Stack()),
				)
				if ww.Status() != 0 {
					return
				}
				if isAPIPath(r.URL.Path) || strings.Contains(r.Header.Get("Accept"), "application/json") {
					writeJSONError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Internal server error")
					return
				}
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			}()
			next.ServeHTTP(ww, r)
		})
	}
}

func requestLogger(logger interface {
	Debug(msg string, args ...any)
}) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			logger.Debug("request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.Status(),
				"bytes", ww.BytesWritten(),
				"duration_ms", time.Since(start).Milliseconds(),
				"request_id", middleware.GetReqID(r.Context()),
			)
		})
	}
}
