package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestAvatarStaticSecurityHeadersAndGuards(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "avatar.png"), []byte("png-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := avatarStatic(dir)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/uploads/avatars/avatar.png", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := rec.Header().Get("Content-Security-Policy"); got != "default-src 'none'; frame-ancestors 'none'" {
		t.Fatalf("Content-Security-Policy = %q", got)
	}

	// Dotfiles, root listing, and traversal are rejected with 404.
	for _, bad := range []string{"/uploads/avatars/", "/uploads/avatars/.hidden", "/uploads/avatars/../secret"} {
		badRec := httptest.NewRecorder()
		h.ServeHTTP(badRec, httptest.NewRequest(http.MethodGet, bad, nil))
		if badRec.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", bad, badRec.Code)
		}
	}
}
