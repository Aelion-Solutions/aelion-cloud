package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

func TestRegisterDaemonRedirectToLoginPage(t *testing.T) {
	log.InitTest()
	srv := httptest.NewServer(http.RedirectHandler("/login", http.StatusFound))
	defer srv.Close()
	_, err := RegisterDaemon(srv.URL, "token", t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "did not answer like an Aelion panel") {
		t.Fatalf("err = %v", err)
	}
}

func TestRegisterDaemonNamesRedirectTarget(t *testing.T) {
	log.InitTest()
	for _, code := range []int{http.StatusMovedPermanently, http.StatusPermanentRedirect} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://panel.example.com"+r.URL.Path, code)
		}))
		dir := t.TempDir()
		_, err := RegisterDaemon(srv.URL, "token", dir)
		srv.Close()
		if err == nil || !strings.Contains(err.Error(), "redirects to https://panel.example.com, use that address") {
			t.Fatalf("code %d: err = %v", code, err)
		}
		if CredentialsExist(dir) {
			t.Fatalf("code %d: credentials saved", code)
		}
	}
}
