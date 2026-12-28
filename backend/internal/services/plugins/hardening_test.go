package plugins

import "testing"

func TestCustomSourceOriginAndDeleteCachedVersionGuard(t *testing.T) {
	prev := CustomSource{
		Provider: ProviderForgejo,
		BaseURL:  "https://git.internal.example",
		Repo:     "org/plugin",
	}
	same := CustomSource{
		Provider: ProviderForgejo,
		BaseURL:  "https://git.internal.example/api/v1",
		Repo:     "org/plugin",
	}
	retargeted := CustomSource{
		Provider: ProviderForgejo,
		BaseURL:  "https://attacker.example",
		Repo:     "org/plugin",
	}
	if !sameCustomSourceOrigin(prev, same) {
		t.Fatal("expected same host/provider/repo to match origin")
	}
	if sameCustomSourceOrigin(prev, retargeted) {
		t.Fatal("expected host change to be treated as different origin")
	}

	svc := &Service{}
	if _, err := svc.DeleteCachedVersion(PackageAero, "."); err == nil || err.Code != "PLUGIN_CACHE_VERSION_INVALID" {
		t.Fatalf("expected PLUGIN_CACHE_VERSION_INVALID for version='.', got %+v", err)
	}
	if _, err := svc.DeleteCachedVersion(PackageAero, ".."); err == nil || err.Code != "PLUGIN_CACHE_VERSION_INVALID" {
		t.Fatalf("expected PLUGIN_CACHE_VERSION_INVALID for version='..', got %+v", err)
	}
}
