package setuptoken

import "testing"

func TestEnsureTokenIsStableAcrossCalls(t *testing.T) {
	dir := t.TempDir()

	first, err := EnsureToken(dir)
	if err != nil {
		t.Fatalf("EnsureToken: %v", err)
	}
	if first == "" {
		t.Fatal("expected non-empty token")
	}

	second, err := EnsureToken(dir)
	if err != nil {
		t.Fatalf("EnsureToken (second call): %v", err)
	}
	if second != first {
		t.Fatalf("expected stable token, got %q then %q", first, second)
	}
}

func TestVerify(t *testing.T) {
	dir := t.TempDir()

	if Verify(dir, "anything") {
		t.Fatal("expected false when no token file exists")
	}

	token, err := EnsureToken(dir)
	if err != nil {
		t.Fatalf("EnsureToken: %v", err)
	}

	if !Verify(dir, token) {
		t.Fatal("expected true for the correct token")
	}
	if Verify(dir, token+"x") {
		t.Fatal("expected false for a wrong token")
	}
	if Verify(dir, "") {
		t.Fatal("expected false for empty input")
	}
}

func TestClear(t *testing.T) {
	dir := t.TempDir()

	if err := Clear(dir); err != nil {
		t.Fatalf("Clear on absent file: %v", err)
	}

	token, err := EnsureToken(dir)
	if err != nil {
		t.Fatalf("EnsureToken: %v", err)
	}
	if err := Clear(dir); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if Verify(dir, token) {
		t.Fatal("expected token to be gone after Clear")
	}
	if err := Clear(dir); err != nil {
		t.Fatalf("Clear again on already-absent file: %v", err)
	}
}
