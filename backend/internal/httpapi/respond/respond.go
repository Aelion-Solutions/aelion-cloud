// Package respond emits the panel's standard JSON envelopes, matching the
// TypeScript backend's utils/response.ts exactly:
//
//	success: { "success": true, "data": T, "message"?: string }
//	error:   { "success": false, "error": { "code", "message", "details"? } }
package respond

import (
	"encoding/json"
	"net/http"
)

// PaginationMeta carries non-breaking sibling pagination metadata alongside "data".
type PaginationMeta struct {
	Total   int  `json:"total"`
	Limit   int  `json:"limit"`
	Offset  int  `json:"offset"`
	HasMore bool `json:"hasMore"`
}

type successEnvelope struct {
	Success    bool            `json:"success"`
	Data       any             `json:"data"`
	Message    *string         `json:"message,omitempty"`
	Pagination *PaginationMeta `json:"pagination,omitempty"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

type errorEnvelope struct {
	Success bool      `json:"success"`
	Error   errorBody `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func Success(w http.ResponseWriter, data any) {
	writeJSON(w, http.StatusOK, successEnvelope{Success: true, Data: data})
}

// SuccessPaginated emits the standard success envelope with a sibling
// "pagination" object while keeping the existing "data" payload intact.
func SuccessPaginated(w http.ResponseWriter, data any, meta PaginationMeta) {
	writeJSON(w, http.StatusOK, successEnvelope{Success: true, Data: data, Pagination: &meta})
}

func SuccessStatus(w http.ResponseWriter, status int, data any) {
	writeJSON(w, status, successEnvelope{Success: true, Data: data})
}

func Created(w http.ResponseWriter, data any) {
	writeJSON(w, http.StatusCreated, successEnvelope{Success: true, Data: data})
}

// OK sends a data:null success with an optional message.
func OK(w http.ResponseWriter, message string) {
	env := successEnvelope{Success: true, Data: nil}
	if message != "" {
		env.Message = &message
	}
	writeJSON(w, http.StatusOK, env)
}

func Error(w http.ResponseWriter, status int, code, message string, details ...any) {
	body := errorBody{Code: code, Message: message}
	if len(details) > 0 && details[0] != nil {
		body.Details = details[0]
	}
	writeJSON(w, status, errorEnvelope{Success: false, Error: body})
}

func BadRequest(w http.ResponseWriter, message string, details ...any) {
	Error(w, http.StatusBadRequest, "BAD_REQUEST", message, details...)
}

func ValidationError(w http.ResponseWriter, message string, details ...any) {
	Error(w, http.StatusBadRequest, "VALIDATION_ERROR", message, details...)
}

func Unauthorized(w http.ResponseWriter, message string) {
	if message == "" {
		message = "Unauthorized"
	}
	Error(w, http.StatusUnauthorized, "UNAUTHORIZED", message)
}

func Forbidden(w http.ResponseWriter, message string) {
	if message == "" {
		message = "Forbidden"
	}
	Error(w, http.StatusForbidden, "FORBIDDEN", message)
}

func NotFound(w http.ResponseWriter, resource string) {
	if resource == "" {
		resource = "Resource"
	}
	Error(w, http.StatusNotFound, "NOT_FOUND", resource+" not found")
}

func Conflict(w http.ResponseWriter, message string) {
	Error(w, http.StatusConflict, "CONFLICT", message)
}

func Internal(w http.ResponseWriter, code, message string) {
	if code == "" {
		code = "INTERNAL_ERROR"
	}
	Error(w, http.StatusInternalServerError, code, message)
}
