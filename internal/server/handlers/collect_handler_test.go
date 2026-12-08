package handlers

import (
	"net/http/httptest"
	"testing"
)

func TestNewCollectDefaultsBodyLimit(t *testing.T) {
	if got := NewCollect(nil, CollectOptions{}).maxBody; got != DefaultMaxBodyBytes {
		t.Fatalf("maxBody = %d, want %d", got, DefaultMaxBodyBytes)
	}
	if got := NewCollect(nil, CollectOptions{MaxBodyBytes: -1}).maxBody; got != DefaultMaxBodyBytes {
		t.Fatalf("maxBody = %d, want %d", got, DefaultMaxBodyBytes)
	}
	if got := NewCollect(nil, CollectOptions{MaxBodyBytes: 100}).maxBody; got != 100 {
		t.Fatalf("maxBody = %d, want 100", got)
	}
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/count", nil)
	r.RemoteAddr = "169.254.1.1:5000"
	r.Header.Add("X-Forwarded-For", "10.0.0.1")
	r.Header.Add("X-Forwarded-For", "10.0.0.2, 203.0.113.7")
	r.Header.Set("X-Real-IP", "10.0.0.3")
	if got := ClientIP(r, true); got != "203.0.113.7" {
		t.Errorf("Cloud Run = %q, want 마지막 값", got)
	}
	if got := ClientIP(r, false); got != "169.254.1.1" {
		t.Errorf("직접 접속 = %q, want 연결 주소", got)
	}
}
