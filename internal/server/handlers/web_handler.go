package handlers

import (
	"bytes"
	"compress/gzip"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"sync"

	"github.com/labstack/echo/v5"
)

// ScreenPaths 는 index.html 을 돌려주는 화면 경로이다. frontend/src/router.ts 의 경로와 같아야 한다.
var ScreenPaths = []string{"/login", "/", "/sites/new", "/sites/:siteId", "/sites/:siteId/settings", "/tokens", "/system"}

// 화면은 같은 출처의 파일과 API 만 쓴다. 스타일의 'unsafe-inline' 은 Vuetify 가 테마를 <style> 로 넣기 때문이다.
const screenCSP = "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; " +
	"object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// Web 은 관리자 화면의 정적 파일을 제공하는 핸들러이다.
type Web struct {
	index []byte
	files map[string]*asset
}

type asset struct {
	contentType string
	body        []byte
	compressed  func() []byte
}

func newAsset(name string, body []byte) *asset {
	return &asset{
		contentType: mime.TypeByExtension(path.Ext(name)),
		body:        body,
		compressed: sync.OnceValue(func() []byte {
			var buf bytes.Buffer
			w := gzip.NewWriter(&buf)
			_, _ = w.Write(body) // 메모리에 쓰므로 실패하지 않는다
			_ = w.Close()
			return buf.Bytes()
		}),
	}
}

// NewWeb 은 빌드한 화면(index.html, assets/)을 읽는다. 화면을 빌드하지 않았으면 nil 이다.
func NewWeb(dist fs.FS) *Web {
	if dist == nil {
		return nil
	}
	index, err := fs.ReadFile(dist, "index.html")
	if err != nil {
		return nil
	}
	w := &Web{index: index, files: map[string]*asset{}}
	entries, _ := fs.ReadDir(dist, "assets") // 없으면 빈 목록이다
	for _, e := range entries {
		if body, err := fs.ReadFile(dist, "assets/"+e.Name()); err == nil {
			w.files[e.Name()] = newAsset(e.Name(), body)
		}
	}
	return w
}

// GetScreen 은 화면 경로에 index.html 을 돌려준다. 배포하면 파일 이름이 바뀌므로 항상 다시 확인하게 한다.
func (h *Web) GetScreen(c *echo.Context) error {
	head := c.Response().Header()
	head.Set("Cache-Control", "no-cache")
	head.Set("Content-Security-Policy", screenCSP)
	head.Set("Referrer-Policy", "same-origin")
	head.Set("X-Content-Type-Options", "nosniff")
	return c.Blob(http.StatusOK, "text/html; charset=utf-8", h.index)
}

// GetAsset 은 /assets 의 파일을 돌려준다. 이름에 내용의 해시가 있으므로 오래 캐시한다.
func (h *Web) GetAsset(c *echo.Context) error {
	a, ok := h.files[strings.TrimPrefix(c.Request().URL.Path, "/assets/")]
	if !ok {
		return echo.ErrNotFound
	}
	head := c.Response().Header()
	head.Set("Cache-Control", "public, max-age=31536000, immutable")
	head.Set("X-Content-Type-Options", "nosniff")
	head.Set("Vary", "Accept-Encoding")
	body := a.body
	if strings.Contains(c.Request().Header.Get("Accept-Encoding"), "gzip") {
		head.Set("Content-Encoding", "gzip")
		body = a.compressed()
	}
	return c.Blob(http.StatusOK, a.contentType, body)
}
