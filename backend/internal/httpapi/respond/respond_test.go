package respond

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func decodeMap(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	assert.Equal(t, "application/json; charset=utf-8", rec.Header().Get("Content-Type"))
	var out map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	return out
}

func TestSuccessEnvelopes(t *testing.T) {
	t.Run("Success", func(t *testing.T) {
		rec := httptest.NewRecorder()
		Success(rec, map[string]string{"k": "v"})
		assert.Equal(t, http.StatusOK, rec.Code)
		body := decodeMap(t, rec)
		assert.Equal(t, true, body["success"])
		assert.Equal(t, map[string]any{"k": "v"}, body["data"])
		_, hasMsg := body["message"]
		assert.False(t, hasMsg)
		_, hasPag := body["pagination"]
		assert.False(t, hasPag)
	})

	t.Run("SuccessPaginated", func(t *testing.T) {
		rec := httptest.NewRecorder()
		SuccessPaginated(rec, []string{"a", "b"}, PaginationMeta{Total: 5, Limit: 2, Offset: 1, HasMore: true})
		assert.Equal(t, http.StatusOK, rec.Code)
		body := decodeMap(t, rec)
		assert.Equal(t, true, body["success"])
		assert.Equal(t, []any{"a", "b"}, body["data"])
		assert.Equal(t, map[string]any{
			"total":   float64(5),
			"limit":   float64(2),
			"offset":  float64(1),
			"hasMore": true,
		}, body["pagination"])
	})

	t.Run("SuccessStatus", func(t *testing.T) {
		rec := httptest.NewRecorder()
		SuccessStatus(rec, http.StatusAccepted, "queued")
		assert.Equal(t, http.StatusAccepted, rec.Code)
		body := decodeMap(t, rec)
		assert.Equal(t, true, body["success"])
		assert.Equal(t, "queued", body["data"])
	})

	t.Run("Created", func(t *testing.T) {
		rec := httptest.NewRecorder()
		Created(rec, map[string]any{"id": "123"})
		assert.Equal(t, http.StatusCreated, rec.Code)
		body := decodeMap(t, rec)
		assert.Equal(t, true, body["success"])
		assert.Equal(t, map[string]any{"id": "123"}, body["data"])
	})

	t.Run("OK with and without message", func(t *testing.T) {
		recWith := httptest.NewRecorder()
		OK(recWith, "Done")
		assert.Equal(t, http.StatusOK, recWith.Code)
		bodyWith := decodeMap(t, recWith)
		assert.Equal(t, true, bodyWith["success"])
		assert.Nil(t, bodyWith["data"])
		assert.Equal(t, "Done", bodyWith["message"])

		recWithout := httptest.NewRecorder()
		OK(recWithout, "")
		assert.Equal(t, http.StatusOK, recWithout.Code)
		bodyWithout := decodeMap(t, recWithout)
		_, hasMsg := bodyWithout["message"]
		assert.False(t, hasMsg)
	})
}

func TestErrorEnvelopes(t *testing.T) {
	cases := []struct {
		name        string
		call        func(w http.ResponseWriter)
		wantStatus  int
		wantCode    string
		wantMessage string
		wantDetails any
	}{
		{
			name:        "Error without details",
			call:        func(w http.ResponseWriter) { Error(w, http.StatusTeapot, "TEAPOT", "Short and stout") },
			wantStatus:  http.StatusTeapot,
			wantCode:    "TEAPOT",
			wantMessage: "Short and stout",
		},
		{
			name:        "Error with nil details omits field",
			call:        func(w http.ResponseWriter) { Error(w, http.StatusBadRequest, "CODE", "Msg", nil) },
			wantStatus:  http.StatusBadRequest,
			wantCode:    "CODE",
			wantMessage: "Msg",
		},
		{
			name: "Error with details",
			call: func(w http.ResponseWriter) {
				Error(w, http.StatusBadRequest, "CODE", "Msg", map[string]any{"field": "name"})
			},
			wantStatus:  http.StatusBadRequest,
			wantCode:    "CODE",
			wantMessage: "Msg",
			wantDetails: map[string]any{"field": "name"},
		},
		{
			name:        "BadRequest",
			call:        func(w http.ResponseWriter) { BadRequest(w, "Invalid input", "extra") },
			wantStatus:  http.StatusBadRequest,
			wantCode:    "BAD_REQUEST",
			wantMessage: "Invalid input",
			wantDetails: "extra",
		},
		{
			name:        "ValidationError",
			call:        func(w http.ResponseWriter) { ValidationError(w, "Bad fields", []any{"a"}) },
			wantStatus:  http.StatusBadRequest,
			wantCode:    "VALIDATION_ERROR",
			wantMessage: "Bad fields",
			wantDetails: []any{"a"},
		},
		{
			name:        "Unauthorized default",
			call:        func(w http.ResponseWriter) { Unauthorized(w, "") },
			wantStatus:  http.StatusUnauthorized,
			wantCode:    "UNAUTHORIZED",
			wantMessage: "Unauthorized",
		},
		{
			name:        "Unauthorized custom",
			call:        func(w http.ResponseWriter) { Unauthorized(w, "Token required") },
			wantStatus:  http.StatusUnauthorized,
			wantCode:    "UNAUTHORIZED",
			wantMessage: "Token required",
		},
		{
			name:        "Forbidden default",
			call:        func(w http.ResponseWriter) { Forbidden(w, "") },
			wantStatus:  http.StatusForbidden,
			wantCode:    "FORBIDDEN",
			wantMessage: "Forbidden",
		},
		{
			name:        "Forbidden custom",
			call:        func(w http.ResponseWriter) { Forbidden(w, "Denied") },
			wantStatus:  http.StatusForbidden,
			wantCode:    "FORBIDDEN",
			wantMessage: "Denied",
		},
		{
			name:        "NotFound default",
			call:        func(w http.ResponseWriter) { NotFound(w, "") },
			wantStatus:  http.StatusNotFound,
			wantCode:    "NOT_FOUND",
			wantMessage: "Resource not found",
		},
		{
			name:        "NotFound custom",
			call:        func(w http.ResponseWriter) { NotFound(w, "Server") },
			wantStatus:  http.StatusNotFound,
			wantCode:    "NOT_FOUND",
			wantMessage: "Server not found",
		},
		{
			name:        "Conflict",
			call:        func(w http.ResponseWriter) { Conflict(w, "Already exists") },
			wantStatus:  http.StatusConflict,
			wantCode:    "CONFLICT",
			wantMessage: "Already exists",
		},
		{
			name:        "Internal default code",
			call:        func(w http.ResponseWriter) { Internal(w, "", "Boom") },
			wantStatus:  http.StatusInternalServerError,
			wantCode:    "INTERNAL_ERROR",
			wantMessage: "Boom",
		},
		{
			name:        "Internal custom code",
			call:        func(w http.ResponseWriter) { Internal(w, "DB_ERROR", "Query failed") },
			wantStatus:  http.StatusInternalServerError,
			wantCode:    "DB_ERROR",
			wantMessage: "Query failed",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tc.call(rec)
			assert.Equal(t, tc.wantStatus, rec.Code)
			body := decodeMap(t, rec)
			assert.Equal(t, false, body["success"])
			errObj, ok := body["error"].(map[string]any)
			require.True(t, ok)
			assert.Equal(t, tc.wantCode, errObj["code"])
			assert.Equal(t, tc.wantMessage, errObj["message"])
			if tc.wantDetails != nil {
				assert.Equal(t, tc.wantDetails, errObj["details"])
			} else {
				_, hasDetails := errObj["details"]
				assert.False(t, hasDetails)
			}
		})
	}
}
