package softwareversions

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCatalogPureHelpersAndGetJSON(t *testing.T) {
	if got, err := List("custom"); err != nil || len(got) != 0 {
		t.Fatalf("List(custom) = (%v, %v)", got, err)
	}
	if got, err := List("unknown-software"); err != nil || got != nil {
		t.Fatalf("List(unknown) = (%v, %v)", got, err)
	}

	flatArr := flattenFillVersions(json.RawMessage(`["1.21.4","1.21.1"]`))
	if len(flatArr) != 2 {
		t.Fatalf("flatten array: %v", flatArr)
	}
	flatMap := flattenFillVersions(json.RawMessage(`{"1.21":["1.21.4","1.21.1"],"1.20":["1.20.6"]}`))
	if len(flatMap) != 3 {
		t.Fatalf("flatten grouped map: %v", flatMap)
	}
	if flattenFillVersions(json.RawMessage(`{invalid`)) != nil {
		t.Fatal("invalid JSON should return nil")
	}

	if CompareMinecraftVersions("1.21.4", "1.21.1") >= 0 {
		t.Fatal("1.21.4 should sort before 1.21.1 (descending)")
	}
	if CompareMinecraftVersions("1.20", "1.20.0") != 0 {
		t.Fatal("1.20 == 1.20.0")
	}
	if CompareMinecraftVersions("1.20.1", "1.21") <= 0 {
		t.Fatal("1.20.1 should sort after 1.21")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ok" {
			_, _ = w.Write([]byte(`{"ok":true}`))
			return
		}
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	var out map[string]bool
	if err := getJSON(srv.URL+"/ok", "application/json", &out); err != nil || !out["ok"] {
		t.Fatalf("getJSON ok: %v %+v", err, out)
	}
	if err := getJSON(srv.URL+"/fail", "", &out); err == nil {
		t.Fatal("expected HTTP error on 502")
	}
}
