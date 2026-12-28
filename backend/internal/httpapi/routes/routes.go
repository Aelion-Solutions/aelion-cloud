// Package routes hosts the thin REST handlers (ports backend/routes/*).
// Business logic lives in internal/services; handlers only decode, delegate
// and shape responses.
package routes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/redis/go-redis/v9"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/middleware/ratelimit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/eventbus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	aerosvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/backups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/clienthealth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/console"
	filessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/files"
	groupssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ha"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/health"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/logs"
	metricssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/metrics"
	nodessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	notifsvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/notifications"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	schedsvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/schedules"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	sftpsvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/sftp"
	tagssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/tags"
	templatessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/templates"
	topologysvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/topology"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/users"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/updater"
)

// Deps carries the constructed services shared by all route modules.
type Deps struct {
	Cfg               *config.Config
	Store             *store.Store
	Redis             *redis.Client
	Auth              *auth.Middleware
	Cookies           auth.Cookies
	CSRF              auth.CSRF
	Users             *users.Service
	Roles             *roles.Service
	Settings          *settings.Service
	Audit             *audit.Logger
	RateLimit         *ratelimit.Limiter
	Cipher            *auth.TOTPCipher
	Nodes             *nodessvc.Service
	Servers           *serverssvc.Service
	ServersAccess     *serverssvc.AccessService
	Aero              *aerosvc.Service
	AeroCreator       *aerosvc.Creator
	SFTP              *sftpsvc.Service
	Console           *console.Service
	ConsoleCmdLimiter *serverssvc.ConsoleCommandLimiter
	Bus               *eventbus.Bus
	Lifecycle         *serverssvc.LifecycleService
	ChangeVersion     *serverssvc.ChangeVersionService
	DesiredSync       *serverssvc.DesiredSync
	ActionThrottle    *serverssvc.ActionThrottler
	Idempotency       *serverssvc.IdempotencyCache
	Topology          *topologysvc.Service
	Templates         *templatessvc.Service
	Groups            *groupssvc.Service
	Tags              *tagssvc.Service
	Plugins           *plugins.Service
	Files             *filessvc.Service
	Logs              *logs.Service
	Health            *health.Checker
	ClientHealth      *clienthealth.Service
	UpdateChecker     *updater.StatusChecker
	PanelUpgradeFn    func(ctx context.Context, input updater.PanelUpdateInput) (*updater.PanelUpdateResult, error)
	Backup            *backups.PanelService
	OffsiteUploader   serverssvc.OffsiteUploader
	Notifications     *notifsvc.Service
	Metrics           *metricssvc.Service
	Schedules         *schedsvc.Service
	Leader            *ha.Manager
	// Jobs is the River-backed dispatch API used by /api/jobs and by
	// template/plugin workers. REST POST /servers/{id}/{action} stays on
	// sync LifecycleService; Jobs API creates use River workers.
	Jobs *jobs.Dispatcher

	// Secrets state for the first-admin-login master secret flow.
	Secrets            *secrets.Manager
	SecretsDataDir     string
	SecretsInstallPath string
}

// maybeInitSecrets ports the first-admin-login master secret generation from
// routes/auth.ts: returns the recovery key exactly once, when the secrets
// file is created.
func (d *Deps) maybeInitSecrets(role string) *string {
	if role != "admin" || d.Secrets == nil || d.SecretsDataDir == "" || d.SecretsInstallPath == "" {
		return nil
	}
	if secrets.FileExists(d.SecretsDataDir) {
		return nil
	}
	log := applog.With("api")
	log.Info("First admin login - generating master secret")
	masterSecret, recoveryKey, err := secrets.Initialize(d.SecretsDataDir, d.SecretsInstallPath, "")
	if err != nil {
		log.Error("Failed to generate master secret", "error", err)
		return nil
	}
	d.Secrets.SetMasterSecret(masterSecret)
	log.Info("Master secret generated successfully")
	return &recoveryKey
}

func (d *Deps) q() *db.Queries { return d.Store.Queries }

func (d *Deps) withAuthRateLimit() func(http.Handler) http.Handler {
	if d == nil || d.RateLimit == nil {
		return func(next http.Handler) http.Handler { return next }
	}
	return d.RateLimit.Auth()
}

// contentDispositionAttachment builds an RFC 6266-safe attachment header value.
func contentDispositionAttachment(filename string) string {
	name := filepath.Base(strings.ReplaceAll(filename, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '"' || r == '\\' || r == ';' {
			return '_'
		}
		return r
	}, strings.TrimSpace(name))
	if name == "" || name == "." || name == ".." {
		name = "download"
	}
	formatted := mime.FormatMediaType("attachment", map[string]string{"filename": name})
	if formatted == "" {
		return `attachment; filename="download"`
	}
	return formatted
}

// decodeOptionalJSONResponse parses an optional JSON body into dst. An empty body (EOF)
// succeeds and leaves dst unchanged; malformed JSON or oversized payloads write
// the corresponding error response and return false.
func decodeOptionalJSONResponse(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		return true
	}
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return true
		}
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			respond.Error(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Request body exceeds maximum allowed size")
			return false
		}
		if errors.Is(err, io.ErrUnexpectedEOF) {
			respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid JSON syntax: unexpected end of input")
			return false
		}
		var syntaxErr *json.SyntaxError
		if errors.As(err, &syntaxErr) {
			respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", fmt.Sprintf("Invalid JSON syntax at byte offset %d", syntaxErr.Offset))
			return false
		}
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) {
			if typeErr.Field != "" {
				respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", fmt.Sprintf("Invalid value type for field %q", typeErr.Field))
				return false
			}
			respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid JSON value type")
			return false
		}
		respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid request data")
		return false
	}
	return true
}

// decodeJSON parses a JSON body into dst; returns false after responding
// with an actionable validation or payload-too-large error envelope.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Request body is empty")
		return false
	}
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			respond.Error(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Request body exceeds maximum allowed size")
			return false
		}
		if errors.Is(err, io.EOF) {
			respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Request body is empty")
			return false
		}
		if errors.Is(err, io.ErrUnexpectedEOF) {
			respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid JSON syntax: unexpected end of input")
			return false
		}
		var syntaxErr *json.SyntaxError
		if errors.As(err, &syntaxErr) {
			respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", fmt.Sprintf("Invalid JSON syntax at byte offset %d", syntaxErr.Offset))
			return false
		}
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) {
			if typeErr.Field != "" {
				respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", fmt.Sprintf("Invalid value type for field %q", typeErr.Field))
				return false
			}
			respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid JSON value type")
			return false
		}
		respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid request data")
		return false
	}
	return true
}

// validationFailed emits the express-validator failure envelope.
func validationFailed(w http.ResponseWriter, details ...any) {
	var d any
	if len(details) > 0 {
		d = details[0]
	}
	respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid request data", d)
}

type expressFieldError struct {
	Type     string `json:"type"`
	Value    any    `json:"value,omitempty"`
	Msg      string `json:"msg"`
	Path     string `json:"path"`
	Location string `json:"location"`
}

func expressField(path string, value any) expressFieldError {
	return expressFieldError{Type: "field", Value: value, Msg: "Invalid value", Path: path, Location: "body"}
}

func expressFieldErrors(fields ...expressFieldError) []expressFieldError {
	return fields
}

// handleServiceErr maps common.ServiceError codes to HTTP responses for all
// REST domains (users, servers, plugins, files, …). Aero keeps its own envelope.
func handleServiceErr(w http.ResponseWriter, err *common.ServiceError) {
	switch err.Code {
	case "NOT_FOUND":
		respond.NotFound(w, strings.Replace(err.Message, " not found", "", 1))
	case "CONFLICT":
		respond.Conflict(w, err.Message)
	case "SERVER_RUNNING", "GROUP_AUTOSCALE_CONFLICT":
		respond.Error(w, http.StatusConflict, err.Code, err.Message)
	case "INVALID_PASSWORD":
		respond.Error(w, http.StatusUnauthorized, err.Code, err.Message)
	case "PROTECTED_USER":
		respond.Forbidden(w, err.Message)
	case "GROUP_MANAGED_SERVER":
		respond.Error(w, http.StatusForbidden, err.Code, err.Message)
	case "ACTION_THROTTLED":
		respond.Error(w, http.StatusTooManyRequests, err.Code, err.Message)
	case "FILE_NODE_UNAVAILABLE", "NODE_OFFLINE", "NODE_DRAINING":
		respond.Error(w, http.StatusServiceUnavailable, err.Code, err.Message)
	case "NO_UPDATES", "INVALID_ROLE", "SELF_DELETE",
		"INVALID_USERNAME", "INVALID_EMAIL", "WEAK_PASSWORD",
		"VALIDATION_ERROR", "INVALID_ACTION", "INVALID_SOFTWARE", "INVALID_VERSION", "NO_CHANGE",
		"NO_AVAILABLE_PORTS", "FORCE_STOP_FAILED", "FORCE_STOP_TIMEOUT", "RESOURCE_VALIDATION_FAILED",
		"GROUP_TEMPLATE_POLICY_VIOLATION", "OWNER_REQUIRED", "ONLINE_MODE_BLOCKED", "INVALID_FILE",
		"FILE_TOO_LARGE", "NO_FILE":
		respond.Error(w, http.StatusBadRequest, err.Code, err.Message)
	default:
		respond.Error(w, http.StatusInternalServerError, err.Code, err.Message)
	}
}

// principal fetches the authenticated identity (set by Auth.Authenticate).
func principal(r *http.Request) *auth.Principal {
	return auth.FromContext(r.Context())
}

func isValidEmail(email string) bool {
	return common.ValidateEmail(email).Valid
}
