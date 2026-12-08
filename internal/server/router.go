// Package server 는 licnt 의 HTTP 계층이다. 라우팅, 미들웨어, 핸들러, 오류 응답을 담는다.
package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gtcheols/rcnd-common/clocks"
	"github.com/labstack/echo/v5"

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

	e.GET("/health/check", health.CheckHealth)
	e.GET("/count.js", collect.GetScript)
	e.GET("/count", collect.CountHit, limit)
	e.POST("/count", collect.CountHit, limit)
	e.OPTIONS("/count", collect.CountPreflight)
	return e
}
