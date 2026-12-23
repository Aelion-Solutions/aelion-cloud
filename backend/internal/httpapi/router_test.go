package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/ui"
)

func testRouterConfig() *config.Config {
	return &config.Config{
		CORS: config.CORS{Origins: []string{"http://localhost:3000"}},
	}
}

func TestNotFoundJSONWithoutUI(t *testing.T) {
	applog.InitTest()
	r := NewRouter(&Deps{Config: testRouterConfig()})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"success":false`) {
		t.Fatalf("expected JSON 404, got %q", rec.Body.String())
	}
}

func TestUIServesRoot(t *testing.T) {
	applog.InitTest()
	uiHandler, err := ui.New("")
	if err != nil {
		t.Fatal(err)
	}
	r := NewRouter(&Deps{Config: testRouterConfig(), UI: uiHandler})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestUIDoesNotStealAPI(t *testing.T) {
	applog.InitTest()
	uiHandler, err := ui.New("")
	if err != nil {
		t.Fatal(err)
	}
	r := NewRouter(&Deps{Config: testRouterConfig(), UI: uiHandler})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/missing-endpoint", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"success":false`) {
		t.Fatalf("expected JSON 404, got %q", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "Panel UI is not built") {
		t.Fatal("UI HTML stolen /api 404")
	}
}
