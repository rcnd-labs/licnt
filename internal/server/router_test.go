package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rcnd-labs/rcnd-common/clocks"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

type fakeCollector struct {
	got []model.HitReq
	err error
}

func (f *fakeCollector) Record(_ context.Context, in model.HitReq) error {
	f.got = append(f.got, in)
	return f.err
}

func serve(h http.Handler, method, target, body string, hdr ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHealthCheck(t *testing.T) {
	rec := serve(New(Deps{}), http.MethodGet, "/health/check", "")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"status":"ok"}` {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}

	down := New(Deps{Health: func(context.Context) error { return errors.New("/tmp/secret/path 에 접근할 수 없음") }})
	rec = serve(down, http.MethodGet, "/health/check", "")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "secret") {
		t.Fatalf("응답에 내부 정보가 있다: %s", rec.Body)
	}
}

func TestUnknownRequests(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{http.MethodPost, "/health/check", http.StatusMethodNotAllowed},
		{http.MethodDelete, "/count", http.StatusMethodNotAllowed},
		{http.MethodGet, "/nothing", http.StatusNotFound},
	} {
		if rec := serve(New(Deps{}), tc.method, tc.path, ""); rec.Code != tc.want {
			t.Errorf("%s %s: status = %d, want %d", tc.method, tc.path, rec.Code, tc.want)
		}
	}
}

// 라우터 앞에서 실행하므로 없는 경로와 허용하지 않는 메서드에도 요청 ID 가 붙고 본문은 비어 있다.
// HEAD 는 히트로 세지 않는다.
func TestUnroutedRequests(t *testing.T) {
	c := &fakeCollector{}
	h := New(Deps{Collector: c})
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/nothing", http.StatusNotFound},
		{http.MethodHead, "/count?site_code=abc&path=/a", http.StatusMethodNotAllowed},
	} {
		rec := serve(h, tc.method, tc.path, "")
		if rec.Code != tc.want || rec.Body.Len() != 0 || len(rec.Header().Get("X-Request-ID")) != 36 {
			t.Errorf("%s %s: status=%d body=%q id=%q", tc.method, tc.path, rec.Code, rec.Body, rec.Header().Get("X-Request-ID"))
		}
	}
	if len(c.got) != 0 {
		t.Fatalf("히트로 센 요청이 있다: %v", c.got)
	}
}

// 요청 ID 는 ctxs 가 만든 값(UUID)이며 요청마다 다르다. 방문자가 보낸 헤더는 쓰지 않는다.
func TestRequestIDHeader(t *testing.T) {
	h := New(Deps{})
	a := serve(h, http.MethodGet, "/health/check", "").Header().Get("X-Request-ID")
	b := serve(h, http.MethodGet, "/health/check", "").Header().Get("X-Request-ID")
	if len(a) != 36 || len(b) != 36 || a == b {
		t.Fatalf("X-Request-ID = %q, %q", a, b)
	}
	if got := serve(h, http.MethodGet, "/health/check", "", "X-Request-ID", "from-client").Header().Get("X-Request-ID"); got == "from-client" {
		t.Fatal("방문자가 보낸 요청 ID 를 그대로 썼다")
	}
}

func TestPanicRecovery(t *testing.T) {
	h := New(Deps{Health: func(context.Context) error { panic("boom") }})
	if rec := serve(h, http.MethodGet, "/health/check", ""); rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}

func TestCountHitGet(t *testing.T) {
	c := &fakeCollector{}
	rec := serve(New(Deps{Collector: c}), http.MethodGet, "/count?site_code=abc&path=/a%3Fx&event=true", "")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/gif" || !strings.HasPrefix(rec.Body.String(), "GIF89a") {
		t.Fatalf("status=%d type=%q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if len(c.got) != 1 || c.got[0].SiteCode != "abc" || c.got[0].Path != "/a?x" || !c.got[0].Event {
		t.Fatalf("받은 히트 = %+v", c.got)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "*" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("헤더 = %v", rec.Header())
	}
}

func TestCountHitPost(t *testing.T) {
	for name, ct := range map[string]string{"text/plain": "text/plain;charset=UTF-8", "json": "application/json"} {
		c := &fakeCollector{}
		rec := serve(New(Deps{Collector: c}), http.MethodPost, "/count", `{"site_code":"abc","path":"/b","event":false}`, "Content-Type", ct)
		if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
			t.Fatalf("%s: status=%d body=%q", name, rec.Code, rec.Body)
		}
		if len(c.got) != 1 || c.got[0].SiteCode != "abc" || c.got[0].Path != "/b" || c.got[0].Event {
			t.Fatalf("%s: 받은 히트 = %+v", name, c.got)
		}
	}
}

func TestCountHitErrors(t *testing.T) {
	big := `{"site_code":"abc","path":"` + strings.Repeat("a", 5000) + `"}`
	for _, tc := range []struct {
		name, method, target, body string
		collectorErr               error
		want                       int
	}{
		{"JSON 이 아님", http.MethodPost, "/count", "not json", nil, http.StatusBadRequest},
		{"본문이 너무 큼", http.MethodPost, "/count", big, nil, http.StatusRequestEntityTooLarge},
		{"없는 사이트", http.MethodGet, "/count?site_code=x&path=/a", "", model.ErrSiteNotFound, http.StatusNotFound},
		{"잘못된 요청", http.MethodGet, "/count", "", model.NewError(model.CodeBadRequest, "x", nil), http.StatusBadRequest},
		{"DB 접근 불가", http.MethodGet, "/count?site_code=x&path=/a", "", model.NewError(model.CodeStoreUnavailable, "x", nil), http.StatusServiceUnavailable},
		{"알 수 없는 오류", http.MethodGet, "/count?site_code=x&path=/a", "", errors.New("raw secret"), http.StatusInternalServerError},
	} {
		c := &fakeCollector{err: tc.collectorErr}
		rec := serve(New(Deps{Collector: c}), tc.method, tc.target, tc.body)
		if rec.Code != tc.want {
			t.Errorf("%s: status = %d, want %d", tc.name, rec.Code, tc.want)
		}
		if rec.Body.Len() != 0 {
			t.Errorf("%s: 오류 응답에 본문이 있다: %q", tc.name, rec.Body)
		}
	}
}

func TestCountPreflight(t *testing.T) {
	rec := serve(New(Deps{}), http.MethodOptions, "/count", "", "Origin", "https://blog.example.com")
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Headers") != "Content-Type" ||
		rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("status=%d header=%v", rec.Code, rec.Header())
	}
}

func TestCountHitReadsRequest(t *testing.T) {
	c := &fakeCollector{}
	h := New(Deps{Collector: c, TrustForwarded: true})
	w := serve(h, http.MethodPost, "/count", `{"site_code":"s","path":"/a","referrer":"https://r.example/","screen_width":390}`,
		"User-Agent", "UA/1", "Accept-Language", "ko", "Origin", "https://blog.example",
		"X-Forwarded-For", "203.0.113.7", "Sec-Purpose", "prefetch")
	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d", w.Code)
	}
	got := c.got[0]
	if got.Referrer != "https://r.example/" || got.ScreenWidth != 390 || string(got.UserAgent) != "UA/1" ||
		string(got.IP) != "203.0.113.7" || got.AcceptLanguage != "ko" || got.Origin != "https://blog.example" || !got.Prefetch {
		t.Fatalf("HitReq = referrer %q width %d lang %q origin %q prefetch %v", got.Referrer, got.ScreenWidth, got.AcceptLanguage, got.Origin, got.Prefetch)
	}
}

func TestRateLimit(t *testing.T) {
	clk := clocks.NewFakeClock(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC))
	h := New(Deps{Collector: &fakeCollector{}, Clock: clk, RateLimitPerMinute: 2, TrustForwarded: true})
	hit := func(ip string) int {
		return serve(h, http.MethodGet, "/count?site_code=s&path=/a", "", "X-Forwarded-For", ip).Code
	}
	for i, want := range []int{200, 200, 429} {
		if got := hit("203.0.113.1"); got != want {
			t.Fatalf("%d 번째 = %d, want %d", i+1, got, want)
		}
	}
	if got := hit("203.0.113.2"); got != 200 {
		t.Fatalf("다른 IP = %d", got)
	}
	clk.Advance(time.Minute)
	if got := hit("203.0.113.1"); got != 200 {
		t.Fatalf("1분 뒤 = %d", got)
	}
}

func TestGetScript(t *testing.T) {
	w := serve(New(Deps{Script: []byte("x()"), ScriptMaxAge: time.Hour}), http.MethodGet, "/count.js", "")
	if w.Code != http.StatusOK || w.Body.String() != "x()" || w.Header().Get("Cache-Control") != "public, max-age=3600" {
		t.Fatalf("status=%d body=%q cache=%q", w.Code, w.Body.String(), w.Header().Get("Cache-Control"))
	}
	if w := serve(New(Deps{}), http.MethodGet, "/count.js", ""); w.Code != http.StatusNotFound {
		t.Fatalf("스크립트 없음 = %d", w.Code)
	}
}
