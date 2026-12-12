package httper

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInvalidRequests(t *testing.T) {
	headers := map[string]string{"X-Test": "value"}
	if got := Get("://invalid", headers); got != "" {
		t.Errorf("Get returned %q", got)
	}
	if got := Post("://invalid", nil, "application/json", headers); got != "" {
		t.Errorf("Post returned %q", got)
	}
	if got, code := ZeroTierGet("://invalid", headers); got != "" || code != 0 {
		t.Errorf("ZeroTierGet returned %q, %d", got, code)
	}
}

func TestHTTPHelpers(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Test") != "value" {
			t.Error("missing request header")
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()
	headers := map[string]string{"X-Test": "value"}
	if got := Get(server.URL, headers); got != "ok" {
		t.Errorf("Get = %q", got)
	}
	if got := Post(server.URL, nil, "application/json", headers); got != "ok" {
		t.Errorf("Post = %q", got)
	}
	if got, code := ZeroTierGet(server.URL, headers); got != "ok" || code != http.StatusAccepted {
		t.Errorf("ZeroTierGet = %q, %d", got, code)
	}
}
