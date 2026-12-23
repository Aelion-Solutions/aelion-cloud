package rpcserver

import (
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/net/http2"
)

func TestH2CServesAPIAndRPCOnSameListener(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/rpc/aelion.cloud.v2.DaemonService/Session", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("daemon-ok"))
	})
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	srv := httptest.NewUnstartedServer(WrapH2C(mux))
	srv.EnableHTTP2 = true
	srv.Start()
	t.Cleanup(srv.Close)

	resp, err := http.Get(srv.URL + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "ok") {
		t.Fatalf("REST: status=%d body=%s", resp.StatusCode, body)
	}

	client := &http.Client{
		Transport: &http2.Transport{
			AllowHTTP: true,
			DialTLS: func(network, addr string, _ *tls.Config) (net.Conn, error) {
				return net.Dial(network, addr)
			},
		},
	}
	resp, err = client.Get(srv.URL + "/rpc/aelion.cloud.v2.DaemonService/Session")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "daemon-ok" {
		t.Fatalf("h2c RPC: status=%d body=%s", resp.StatusCode, body)
	}
}

func TestWrapH2CHTTP1Fallback(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(r.Proto))
	})
	srv := httptest.NewServer(WrapH2C(handler))
	t.Cleanup(srv.Close)

	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if !strings.HasPrefix(string(body), "HTTP/1") {
		t.Fatalf("expected HTTP/1.x through h2c wrapper, got %q", body)
	}
}
