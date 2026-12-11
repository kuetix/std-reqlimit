package reqlimit

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRemoteAddrKeyStripsPort(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "203.0.113.7:54321"

	if got := RemoteAddrKey(r); got != "203.0.113.7" {
		t.Fatalf("expected port stripped, got %q", got)
	}
}

func TestRemoteAddrKeyDistinguishesDifferentConnectionsFromSameIP(t *testing.T) {
	r1 := httptest.NewRequest(http.MethodGet, "/", nil)
	r1.RemoteAddr = "203.0.113.7:1111"
	r2 := httptest.NewRequest(http.MethodGet, "/", nil)
	r2.RemoteAddr = "203.0.113.7:2222"

	// Same client IP, different ephemeral ports (two separate TCP
	// connections) - this is the exact case the port-stripping fix exists
	// for: without it, these would land in two different buckets and
	// silently defeat the per-caller limit for non-keep-alive traffic.
	if RemoteAddrKey(r1) != RemoteAddrKey(r2) {
		t.Fatalf("expected the same key for the same client IP regardless of port: %q vs %q", RemoteAddrKey(r1), RemoteAddrKey(r2))
	}
}

func TestRemoteAddrKeyFallsBackOnUnparseableAddr(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "not-a-host-port"

	if got := RemoteAddrKey(r); got != "not-a-host-port" {
		t.Fatalf("expected passthrough on unparseable RemoteAddr, got %q", got)
	}
}
