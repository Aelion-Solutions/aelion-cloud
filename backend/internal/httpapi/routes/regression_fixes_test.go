package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
)

func TestHandleTemplateServiceErrValidationCodesReturn400(t *testing.T) {
	codes := []string{
		"INVALID_NAME",
		"INVALID_SOFTWARE",
		"INVALID_CATEGORY",
		"INVALID_VERSION",
		"INVALID_COMPATIBILITY",
		"INVALID_DEFAULT_CONFIG",
	}
	for _, code := range codes {
		rec := httptest.NewRecorder()
		handleTemplateServiceErr(rec, common.Err("invalid input", code))
		assert.Equal(t, http.StatusBadRequest, rec.Code, "expected 400 for %s", code)
	}
}
