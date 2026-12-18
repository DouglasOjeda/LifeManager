package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5/middleware"
)

func TestClientIP(t *testing.T) {
	const (
		viewer = "203.0.113.7"   // the real client
		edge   = "130.176.10.20" // a CloudFront edge, added by Caddy
		caddy  = "172.18.0.2:41234"
	)
	tests := []struct {
		name       string
		prod       bool
		remoteAddr string
		xff        []string
		want       string
	}{
		{
			name:       "prod: CloudFront then Caddy",
			prod:       true,
			remoteAddr: caddy,
			xff:        []string{viewer + ", " + edge},
			want:       viewer,
		},
		{
			name:       "prod: viewer sent its own X-Forwarded-For",
			prod:       true,
			remoteAddr: caddy,
			xff:        []string{"6.6.6.6, 7.7.7.7, " + viewer + ", " + edge},
			want:       viewer,
		},
		{
			name:       "prod: only one hop, no client IP",
			prod:       true,
			remoteAddr: caddy,
			xff:        []string{edge},
			want:       "",
		},
		{
			name:       "prod: no header (deploy health check), no client IP",
			prod:       true,
			remoteAddr: caddy,
			want:       "",
		},
		{
			name:       "prod: garbage in the trusted position",
			prod:       true,
			remoteAddr: caddy,
			xff:        []string{"not-an-ip, " + edge},
			want:       "",
		},
		{
			name:       "local: TCP peer, header ignored",
			prod:       false,
			remoteAddr: "127.0.0.1:50000",
			xff:        []string{"6.6.6.6, 7.7.7.7"},
			want:       "127.0.0.1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			h := clientIP(tt.prod)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				got = middleware.GetClientIP(r.Context())
			}))
			req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
			req.RemoteAddr = tt.remoteAddr
			for _, v := range tt.xff {
				req.Header.Add("X-Forwarded-For", v)
			}
			h.ServeHTTP(httptest.NewRecorder(), req)
			if got != tt.want {
				t.Errorf("client IP = %q, want %q", got, tt.want)
			}
		})
	}
}
