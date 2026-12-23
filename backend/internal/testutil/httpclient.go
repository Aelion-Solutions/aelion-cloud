//go:build integration

package testutil

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"strings"
)

// SessionClient holds cookie jar state and the JWT from browser login.
type SessionClient struct {
	HTTP        *http.Client
	AccessToken string
	CSRFToken   string
}

func (h *Harness) LoginSession(username, password string) *SessionClient {
	h.T.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		h.T.Fatalf("cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}

	req, _ := http.NewRequestWithContext(h.Ctx, http.MethodGet, h.PanelServer.URL+"/api/auth/csrf-token", nil)
	resp, err := client.Do(req)
	if err != nil {
		h.T.Fatalf("csrf: %v", err)
	}
	defer resp.Body.Close()
	var csrfEnv Envelope
	if err := json.NewDecoder(resp.Body).Decode(&csrfEnv); err != nil {
		h.T.Fatalf("decode csrf: %v", err)
	}
	var csrf struct {
		Token string `json:"csrfToken"`
	}
	MustSuccess(h.T, resp, csrfEnv, &csrf)

	loginBody := map[string]any{"username": username, "password": password}
	raw, _ := json.Marshal(loginBody)
	loginReq, _ := http.NewRequestWithContext(h.Ctx, http.MethodPost, h.PanelServer.URL+"/api/auth/login", strings.NewReader(string(raw)))
	loginReq.Header.Set("Content-Type", "application/json")
	loginReq.Header.Set("X-CSRF-Token", csrf.Token)
	loginResp, err := client.Do(loginReq)
	if err != nil {
		h.T.Fatalf("login: %v", err)
	}
	defer loginResp.Body.Close()
	var loginEnv Envelope
	if err := json.NewDecoder(loginResp.Body).Decode(&loginEnv); err != nil {
		h.T.Fatalf("decode login: %v", err)
	}
	var loginData struct {
		AccessToken string `json:"accessToken"`
	}
	MustSuccess(h.T, loginResp, loginEnv, &loginData)
	if loginData.AccessToken == "" {
		h.T.Fatal("login response missing accessToken")
	}
	return &SessionClient{HTTP: client, AccessToken: loginData.AccessToken, CSRFToken: csrf.Token}
}

func (h *Harness) DoWithClient(sc *SessionClient, method, path string, body any, headers http.Header) (*http.Response, Envelope) {
	h.T.Helper()
	var reader *strings.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = strings.NewReader(string(raw))
	} else {
		reader = strings.NewReader("")
	}
	req, err := http.NewRequestWithContext(h.Ctx, method, h.PanelServer.URL+path, reader)
	if err != nil {
		h.T.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if sc != nil && sc.AccessToken != "" {
		req.Header.Set("Authorization", "Bearer "+sc.AccessToken)
	}
	for k, vals := range headers {
		for _, v := range vals {
			req.Header.Add(k, v)
		}
	}
	httpClient := http.DefaultClient
	if sc != nil && sc.HTTP != nil {
		httpClient = sc.HTTP
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		h.T.Fatalf("do request: %v", err)
	}
	var env Envelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		resp.Body.Close()
		h.T.Fatalf("decode envelope: %v", err)
	}
	resp.Body.Close()
	return resp, env
}

func (h *Harness) DoAPIKey(method, path, apiKey string, body any) (*http.Response, Envelope) {
	headers := http.Header{}
	headers.Set("X-API-Key", apiKey)
	return h.Do(method, path, body, headers)
}
