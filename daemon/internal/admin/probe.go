package admin

import (
	"net/http"
	"time"
)

// ProbeBackendHealth checks whether the panel HTTP /health endpoint responds OK.
func ProbeBackendHealth(backendURL string, timeout time.Duration) bool {
	if timeout == 0 {
		timeout = 5 * time.Second
	}
	client := &http.Client{Timeout: timeout}
	url := stringsTrimRightSlash(backendURL) + "/health"
	resp, err := client.Get(url)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

func stringsTrimRightSlash(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}
