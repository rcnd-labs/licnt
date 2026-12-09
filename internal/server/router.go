// Package server 는 licnt 의 HTTP 계층이다. 라우팅, 미들웨어, 핸들러, 오류 응답을 담는다.
package server

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/rcnd-labs/rcnd-common/clocks"

	"github.com/gtcheols/rcnd-licnt/internal/server/handlers"
)

// Deps 는 server 가 쓰는 의존성이다.
type Deps struct {
	Collector    handlers.Collector
	Health       func(ctx context.Context) error // 복원이 끝나고 DB 에 접근할 수 있으면 nil. 비우면 항상 정상
	Clock        clocks.Clock                    // 비우면 실제 시계
	MaxBodyBytes int64                           // 수집 요청 본문 상한. 0 은 기본값

	TrustForwarded     bool          // 방문자 IP 를 X-Forwarded-For 의 마지막 값에서 읽는다 (Cloud Run)
	RateLimitPerMinute int           // IP 별 수집 요청 상한. 0 은 제한 없음
	Script             []byte        // count.js
	ScriptMaxAge       time.Duration // count.js 의 캐시 허용 시간
	Web                fs.FS         // 빌드한 관리자 화면. 없으면 화면 경로를 등록하지 않는다

	// 관리·통계·카운터. nil 이면 해당 경로를 등록하지 않는다. (Auth 가 nil 이면 /v1 은 로그인할 수 없다)
	Auth          handlers.Authenticator
	Sites         handlers.SiteAdmin
	Tokens        handlers.TokenAdmin // nil 이면 토큰 관리 경로를 등록하지 않는다
	TokenAuth     TokenAuthenticator  // nil 이면 통계는 관리자 세션으로만 조회한다
	Stats         StatsService
	BaseURL       string            // 설치 코드의 주소와 출처 확인
	SecureCookie  bool              // 세션 쿠키를 HTTPS 로만 보낸다
	CounterMaxAge time.Duration     // GetCounter 의 캐시 허용 시간
	Storage       *handlers.Storage // nil 이면 시스템 상태 경로를 등록하지 않는다
}

// StatsService 는 통계, 카운터, 사이트 방문 요약을 제공한다. *stats.Service 가 구현한다.
type StatsService interface {
	handlers.StatsQuery
	handlers.CounterQuery
	handlers.VisitCounter
}

// New 는 licnt 의 모든 경로를 처리하는 핸들러를 만든다. 반환값은 Echo 이지만 http.Handler 로만 다룬다.
func New(d Deps) http.Handler {
	if d.Clock == nil {
		d.Clock = clocks.SystemClock()
	}
	collect := handlers.NewCollect(d.Collector, handlers.CollectOptions{
		MaxBodyBytes: d.MaxBodyBytes, TrustForwarded: d.TrustForwarded, Script: d.Script, ScriptMaxAge: d.ScriptMaxAge,
	})
	limit := rateLimit(d.RateLimitPerMinute, d.Clock, func(c *echo.Context) string {
		return handlers.ClientIP(c.Request(), d.TrustForwarded)
	})
	health := handlers.NewHealth(d.Health)

	e := echo.New()
	e.Logger = slog.New(slog.DiscardHandler) // 로그는 rcnd-common 의 logs 로 남긴다
	e.HTTPErrorHandler = handlers.HandleError
	e.Pre(observe(d.Clock)) // 라우팅 전에 실행하므로 없는 경로(404)와 허용하지 않는 메서드(405)도 포함한다

	if web := handlers.NewWeb(d.Web); web != nil {
		for _, p := range handlers.ScreenPaths {
			e.GET(p, web.GetScreen)
		}
		e.GET("/assets/*", web.GetAsset)
	}
	e.GET("/health/check", health.CheckHealth)
	e.GET("/count.js", collect.GetScript)
	e.GET("/count", collect.CountHit, limit)
	e.POST("/count", collect.CountHit, limit)
	e.OPTIONS("/count", collect.CountPreflight)

	authn := handlers.NewAuth(d.Auth, d.SecureCookie)
	csrf := sameOrigin(d.BaseURL)
	loginLimit := rateLimit(loginPerMinute, d.Clock, func(c *echo.Context) string {
		return handlers.ClientIP(c.Request(), d.TrustForwarded)
	})
	e.POST("/v1/auth/login", authn.Login, noStore, csrf, loginLimit)
	e.POST("/v1/auth/logout", authn.Logout, noStore, csrf)

	if d.Sites == nil || d.Stats == nil {
		return e
	}
	counter := handlers.NewCounter(d.Stats, d.CounterMaxAge)
	e.GET("/counter", counter.GetCounter, limit)

	session := requireSession(d.Auth)
	adm := handlers.NewAdmin(d.Sites, d.Stats, d.BaseURL, d.TrustForwarded)
	e.GET("/v1/admin/sites", adm.ListSites, noStore, session)
	e.POST("/v1/admin/sites", adm.CreateSite, noStore, session, csrf)
	e.GET("/v1/admin/sites/:siteId", adm.GetSite, noStore, session)
	e.PATCH("/v1/admin/sites/:siteId", adm.UpdateSite, noStore, session, csrf)
	e.DELETE("/v1/admin/sites/:siteId", adm.DeleteSite, noStore, session, csrf)

	if d.Storage != nil {
		e.GET("/v1/admin/storage", d.Storage.GetStorage, noStore, session)
	}

	if d.Tokens != nil {
		tok := handlers.NewTokenAdmin(d.Tokens)
		e.GET("/v1/admin/tokens", tok.ListTokens, noStore, session)
		e.POST("/v1/admin/tokens", tok.CreateToken, noStore, session, csrf)
		e.DELETE("/v1/admin/tokens/:tokenId", tok.RevokeToken, noStore, session, csrf)
	}

	st := handlers.NewStats(d.Stats)
	read := sessionOrToken(d.Auth, d.TokenAuth)
	e.GET("/v1/sites/:siteId", st.GetSiteInfo, noStore, read)
	e.GET("/v1/sites/:siteId/summary", st.GetSummary, noStore, read)
	e.GET("/v1/sites/:siteId/paths", st.ListPaths, noStore, read)
	e.GET("/v1/sites/:siteId/dimensions/:kind", st.ListDimension, noStore, read)
	e.GET("/v1/sites/:siteId/export", st.ExportStats, noStore, read)
	return e
}
