package server

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gtcheols/rcnd-licnt/internal/server/handlers"
)

func webRequest(h http.Handler, path, encoding string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if encoding != "" {
		req.Header.Set("Accept-Encoding", encoding)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestWeb(t *testing.T) {
	h := New(Deps{Web: fstest.MapFS{
		"index.html":    {Data: []byte("<!doctype html>app")},
		"assets/a-1.js": {Data: []byte("console.log(1)")},
	}})

	for _, p := range []string{"/", "/login", "/sites/new", "/sites/abc", "/sites/abc/settings?period=today"} {
		rec := webRequest(h, p, "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "app") {
			t.Fatalf("%s: %d %q", p, rec.Code, rec.Body)
		}
		if rec.Header().Get("Cache-Control") != "no-cache" || rec.Header().Get("Content-Security-Policy") == "" {
			t.Fatalf("%s: header %v", p, rec.Header())
		}
	}

	rec := webRequest(h, "/assets/a-1.js", "")
	if rec.Code != http.StatusOK || rec.Body.String() != "console.log(1)" || rec.Header().Get("Content-Encoding") != "" ||
		!strings.Contains(rec.Header().Get("Content-Type"), "javascript") ||
		!strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("asset: %d %q %v", rec.Code, rec.Body, rec.Header())
	}

	rec = webRequest(h, "/assets/a-1.js", "br, gzip")
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	if body, _ := io.ReadAll(zr); string(body) != "console.log(1)" || rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("gzip: %q %v", body, rec.Header())
	}

	for _, p := range []string{"/assets/none.js", "/assets/../index.html", "/assets/", "/nothing", "/v1/none"} {
		if rec := webRequest(h, p, ""); rec.Code != http.StatusNotFound {
			t.Fatalf("%s: %d", p, rec.Code)
		}
	}
}

func TestWebNotBuilt(t *testing.T) {
	h := New(Deps{Web: fstest.MapFS{}})
	if rec := webRequest(h, "/", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("%d", rec.Code)
	}
}

// 화면 코드의 경로와 서버가 index.html 을 돌려주는 경로가 같은지 확인한다.
func TestScreenPathsMatchRouter(t *testing.T) {
	src, err := os.ReadFile("../../frontend/src/router.ts")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range regexp.MustCompile(`path: '([^']+)'`).FindAllStringSubmatch(string(src), -1) {
		if !strings.Contains(m[1], "(") { // 찾을 수 없음 화면
			got = append(got, m[1])
		}
	}
	if strings.Join(got, " ") != strings.Join(handlers.ScreenPaths, " ") {
		t.Fatalf("router.ts %v, ScreenPaths %v", got, handlers.ScreenPaths)
	}
}
