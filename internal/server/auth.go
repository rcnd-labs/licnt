package server

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/server/handlers"
)

// 로그인 시도 상한 (IP 별 1분). 비밀번호를 대입해 보는 것을 늦춘다.
const loginPerMinute = 5

// requireSession 은 관리자 세션 쿠키가 유효한 요청만 통과시킨다. a 가 nil 이면 모두 거부한다.
func requireSession(a handlers.Authenticator) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			cookie, err := c.Request().Cookie(handlers.SessionCookie)
			if a == nil || err != nil {
				return handlers.WriteError(c, model.NewError(model.CodeUnauthorized, "login required", nil))
			}
			if err := a.Verify(cookie.Value); err != nil {
				return handlers.WriteError(c, err)
			}
			return next(c)
		}
	}
}

// sameOrigin 은 다른 출처의 브라우저가 보낸 변경 요청을 거부한다. (CSRF 방어. 쿠키의 SameSite=Strict 에 더한다)
// Origin 이 없는 요청은 브라우저의 교차 출처 요청이 아니므로 통과시킨다.
// 허용하는 출처는 요청의 Host 와, 설정했다면 baseURL 의 host 이다.
func sameOrigin(baseURL string) echo.MiddlewareFunc {
	base := ""
	if u, err := url.Parse(baseURL); err == nil {
		base = u.Host
	}
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			r := c.Request()
			origin := r.Header.Get("Origin")
			if origin != "" && r.Method != http.MethodGet && r.Method != http.MethodHead {
				u, err := url.Parse(origin)
				if err != nil || u.Host == "" || !(strings.EqualFold(u.Host, r.Host) || strings.EqualFold(u.Host, base)) {
					return handlers.WriteError(c, model.NewError(model.CodePermissionDenied, "cross origin request", nil))
				}
			}
			return next(c)
		}
	}
}

// noStore 는 관리 API 의 응답을 캐시하지 않게 한다.
func noStore(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		return next(c)
	}
}
