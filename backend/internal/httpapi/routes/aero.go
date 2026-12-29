// aero.go ports backend/routes/aero.ts + backend/middleware/aero-auth.ts:
// the Aelion Aero plugin panel API (/api/aero/v1). Response shapes follow
// the Aero plugin contract (ok/error envelope on failure, raw payload on
// success) - NOT the standard panel success/error envelope used elsewhere,
// since deployed Aero plugins parse these bodies directly.
package routes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	aerosvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
)

var aeroLog = applog.With("api")

type aeroCtxKey struct{}

// aeroPrincipal mirrors AeroAuthRequest.aeroServer.
type aeroPrincipal struct {
	ID       string
	Name     string
	Software string
	Status   string
}

func aeroFromContext(ctx context.Context) *aeroPrincipal {
	p, _ := ctx.Value(aeroCtxKey{}).(*aeroPrincipal)
	return p
}

// aeroJSON writes a raw (unwrapped) JSON body - the Aero contract has no
// success envelope.
func aeroJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func computeAeroETag(raw []byte) string {
	sum := sha256.Sum256(raw)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

// ifNoneMatchMatches checks RFC 9110 §13.1.2 weak ETag comparison against a
// comma-separated If-None-Match header (supporting * and W/ prefixes).
func ifNoneMatchMatches(headerVal, etag string) bool {
	if strings.TrimSpace(headerVal) == "" {
		return false
	}
	target := strings.TrimPrefix(strings.TrimSpace(etag), "W/")
	for _, candidate := range strings.Split(headerVal, ",") {
		c := strings.TrimSpace(candidate)
		if c == "*" {
			return true
		}
		c = strings.TrimPrefix(c, "W/")
		if c == target {
			return true
		}
	}
	return false
}

// aeroJSONWithETag encodes body as JSON, emits an ETag + Cache-Control header,
// and short-circuits with 304 Not Modified when If-None-Match matches.
func aeroJSONWithETag(w http.ResponseWriter, r *http.Request, body any) {
	raw, err := json.Marshal(body)
	if err != nil {
		aeroErr(w, http.StatusInternalServerError, "ENCODE_ERROR", "Failed to encode response")
		return
	}
	raw = append(raw, '\n')
	etag := computeAeroETag(raw)
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "no-cache")
	if ifNoneMatchMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

type aeroErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type aeroErrorEnvelope struct {
	Ok    bool          `json:"ok"`
	Error aeroErrorBody `json:"error"`
}

// aeroErr ports the `{ ok: false, error: { code, message } }` envelope used
// by every error response in routes/aero.ts.
func aeroErr(w http.ResponseWriter, status int, code, message string) {
	aeroJSON(w, status, aeroErrorEnvelope{Ok: false, Error: aeroErrorBody{Code: code, Message: message}})
}

// authenticateAeroServer ports authenticateAeroServer: validates
// `Authorization: Bearer <token>` against aeroTokenHash and binds the
// resolved server onto the request context.
func (d *Deps) authenticateAeroServer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if !strings.HasPrefix(authHeader, "Bearer ") {
			aeroErr(w, http.StatusUnauthorized, "UNAUTHORIZED", "Aero Bearer token required")
			return
		}
		token := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		if token == "" {
			aeroErr(w, http.StatusUnauthorized, "UNAUTHORIZED", "Aero Bearer token required")
			return
		}

		ref, err := d.Aero.FindServerByAeroToken(r.Context(), token)
		if err != nil {
			aeroLog.Error("Aero auth error:", "error", err)
			aeroErr(w, http.StatusInternalServerError, "AUTH_ERROR", "Authentication failed")
			return
		}
		if ref == nil {
			aeroErr(w, http.StatusUnauthorized, "INVALID_AERO_TOKEN", "Invalid Aero token")
			return
		}

		principal := &aeroPrincipal{ID: ref.ID, Name: ref.Name, Software: ref.Software, Status: ref.Status}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), aeroCtxKey{}, principal)))
	})
}

// aeroServiceErrStatus maps common.ServiceError.Code to an HTTP status,
// matching each route's specific TS mapping (GET routes only special-case
// NOT_FOUND; create routes also special-case validation-shaped codes).
func aeroGetErrStatus(code string) int {
	if code == "NOT_FOUND" {
		return http.StatusNotFound
	}
	return http.StatusInternalServerError
}

// RegisterAeroV1 mounts /api/aero/v1 (routes/aero.ts's router).
func (d *Deps) RegisterAeroV1(r chi.Router) {
	r.Route("/aero/v1", func(r chi.Router) {
		if d.RateLimit != nil && (d.Cfg == nil || d.Cfg.RateLimit.Enabled) {
			r.Use(d.RateLimit.Aero())
		}
		r.Use(d.authenticateAeroServer)

		// GET /api/aero/v1/health - any valid Aero server token.
		r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
			aeroJSON(w, http.StatusOK, aerosvc.GetAeroHealthPayload())
		})

		// POST /api/aero/v1/self/status - backend Aero pushes live MOTD /
		// player counts for fleet consumers (Signs).
		r.Post("/self/status", func(w http.ResponseWriter, r *http.Request) {
			principal := aeroFromContext(r.Context())
			if principal == nil {
				aeroErr(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing Aero server context")
				return
			}
			body := decodeAeroSelfStatusBody(r)
			d.Aero.RecordAeroSelfStatus(r.Context(), principal.ID, body)
			aeroJSON(w, http.StatusOK, map[string]any{"ok": true})
		})

		// GET /api/aero/v1/servers - fleet list for the same owner as the
		// calling Aero server.
		r.Get("/servers", func(w http.ResponseWriter, r *http.Request) {
			principal := aeroFromContext(r.Context())
			if principal == nil {
				aeroErr(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing Aero server context")
				return
			}
			list, svcErr := d.Aero.ListAeroServersForActor(r.Context(), principal.ID)
			if svcErr != nil {
				aeroErr(w, aeroGetErrStatus(svcErr.Code), svcErr.Code, svcErr.Message)
				return
			}
			aeroJSONWithETag(w, r, list)
		})

		// GET /api/aero/v1/servers/{id} - token must belong to the
		// requested server.
		r.Get("/servers/{id}", func(w http.ResponseWriter, r *http.Request) {
			requestedID := chi.URLParam(r, "id")
			principal := aeroFromContext(r.Context())
			if principal == nil || principal.ID != requestedID {
				aeroErr(w, http.StatusForbidden, "FORBIDDEN", "Token is not authorized for this server")
				return
			}
			info, svcErr := d.Aero.GetAeroServerInfo(r.Context(), requestedID)
			if svcErr != nil {
				aeroErr(w, aeroGetErrStatus(svcErr.Code), svcErr.Code, svcErr.Message)
				return
			}
			aeroJSONWithETag(w, r, info)
		})

		// POST /api/aero/v1/servers - create a server from a proxy Aero
		// token, then attach it as a proxy child.
		r.Post("/servers", func(w http.ResponseWriter, r *http.Request) {
			principal := aeroFromContext(r.Context())
			if principal == nil {
				aeroErr(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing Aero server context")
				return
			}
			var body aerosvc.CreateServerBody
			_ = decodeJSONOptional(r, &body)

			created, svcErr := d.AeroCreator.CreateServerFromAero(r.Context(), principal.ID, body)
			if svcErr != nil {
				aeroErr(w, aeroCreateServerErrStatus(svcErr.Code), svcErr.Code, svcErr.Message)
				return
			}
			d.Aero.InvalidateAllFleetCache()
			aeroJSON(w, http.StatusCreated, created)
		})

		// GET /api/aero/v1/groups - same-owner groups with member live
		// snapshots (for signs and other first-party plugins).
		r.Get("/groups", func(w http.ResponseWriter, r *http.Request) {
			principal := aeroFromContext(r.Context())
			if principal == nil {
				aeroErr(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing Aero server context")
				return
			}
			list, svcErr := d.Aero.ListAeroGroupsForActor(r.Context(), principal.ID)
			if svcErr != nil {
				aeroErr(w, aeroGetErrStatus(svcErr.Code), svcErr.Code, svcErr.Message)
				return
			}
			aeroJSONWithETag(w, r, list)
		})

		// POST /api/aero/v1/groups - create group from proxy Aero token.
		r.Post("/groups", func(w http.ResponseWriter, r *http.Request) {
			principal := aeroFromContext(r.Context())
			if principal == nil {
				aeroErr(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing Aero server context")
				return
			}
			var body map[string]any
			_ = decodeJSONOptional(r, &body)
			created, svcErr := d.AeroCreator.CreateGroupFromAero(r.Context(), principal.ID, body)
			if svcErr != nil {
				aeroErr(w, aeroCreateServerErrStatus(svcErr.Code), svcErr.Code, svcErr.Message)
				return
			}
			d.Aero.InvalidateAllFleetCache()
			aeroJSON(w, http.StatusCreated, created)
		})
	})
}

// aeroCreateServerErrStatus ports POST /servers's status mapping in
// routes/aero.ts.
func aeroCreateServerErrStatus(code string) int {
	switch code {
	case "VALIDATION_ERROR", "CONFLICT", "INVALID_PROXY":
		return http.StatusBadRequest
	case "NOT_FOUND":
		return http.StatusNotFound
	default:
		return http.StatusInternalServerError
	}
}

func jsonStringPtr(raw map[string]any, key string) *string {
	if s, ok := raw[key].(string); ok {
		return &s
	}
	return nil
}

func jsonFiniteFloat64(raw map[string]any, key string) (float64, bool) {
	if n, ok := raw[key].(float64); ok && !math.IsNaN(n) && !math.IsInf(n, 0) {
		return n, true
	}
	return 0, false
}

func isValidAeroTps(n float64) bool {
	return !math.IsNaN(n) && !math.IsInf(n, 0) && n >= 0 && n <= 100
}

func parseAeroTps(raw any) (float64, bool) {
	switch v := raw.(type) {
	case float64:
		if isValidAeroTps(v) {
			return v, true
		}
	case []any:
		if len(v) > 0 {
			if n, ok := v[0].(float64); ok && isValidAeroTps(n) {
				return n, true
			}
		}
	}
	return 0, false
}

// decodeAeroSelfStatusBody ports recordAeroSelfStatus's dynamic-type body
// parsing: values of the wrong JSON type are ignored (not a 400), matching
// TS's `typeof body.x === '...'` guards instead of a strict schema decode.
func decodeAeroSelfStatusBody(r *http.Request) aerosvc.AeroSelfStatusBody {
	var raw map[string]any
	_ = decodeJSONOptional(r, &raw)

	body := aerosvc.AeroSelfStatusBody{
		Motd:            jsonStringPtr(raw, "motd"),
		CustomState:     jsonStringPtr(raw, "customState"),
		GameGroup:       jsonStringPtr(raw, "gameGroup"),
		MapName:         jsonStringPtr(raw, "mapName"),
		ReadinessState:  jsonStringPtr(raw, "readinessState"),
		ReadinessReason: jsonStringPtr(raw, "readinessReason"),
		Modules:         aerosvc.ParseModuleReport(raw),
	}
	if n, ok := jsonFiniteFloat64(raw, "currentPlayers"); ok {
		v := int32(n)
		body.CurrentPlayers = &v
	}
	if n, ok := jsonFiniteFloat64(raw, "maxPlayers"); ok {
		v := int32(n)
		body.MaxPlayers = &v
	}
	if n, ok := parseAeroTps(raw["tps"]); ok {
		v := n
		body.Tps = &v
	}
	if n, ok := jsonFiniteFloat64(raw, "mspt"); ok {
		v := n
		body.Mspt = &v
	}
	if lj, ok := raw["localJoinable"].(bool); ok {
		v := lj
		body.LocalJoinable = &v
	}
	return body
}
