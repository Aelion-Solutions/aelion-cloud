//go:build integration

package testutil

import (
	"crypto/tls"
	"net"
	"net/http"

	"golang.org/x/net/http2"
)

// H2CClient returns an HTTP client suitable for Connect/gRPC over cleartext h2c.
func H2CClient() *http.Client {
	return &http.Client{
		Transport: &http2.Transport{
			AllowHTTP: true,
			DialTLS: func(network, addr string, _ *tls.Config) (net.Conn, error) {
				return net.Dial(network, addr)
			},
		},
	}
}
