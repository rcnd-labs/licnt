package server

import (
	"sync"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/rcnd-labs/rcnd-common/clocks"
	"github.com/rcnd-labs/rcnd-common/dss"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/server/handlers"
)

// 요청 수를 기억하는 IP 의 상한. 넘으면 가장 오래 오지 않은 IP 부터 잊는다.
const rateLimitCapacity = 10000

type window struct {
	start time.Time
	n     int
}

// rateLimit 은 방문자 IP 별로 1분에 limit 번까지만 받는다. 0 이하이면 제한하지 않는다.
// 횟수는 이 인스턴스의 메모리에만 있다. 사전 요청(OPTIONS)은 세지 않는다.
func rateLimit(limit int, clk clocks.Clock, clientIP func(*echo.Context) string) echo.MiddlewareFunc {
	var mu sync.Mutex
	seen := dss.NewLRUCacheStore[window](rateLimitCapacity)
	allow := func(ip string) bool {
		now := clk.Now()
		mu.Lock()
		defer mu.Unlock()
		w, ok := seen.Get(ip)
		if !ok || now.Sub(w.start) >= time.Minute {
			w = window{start: now}
		}
		w.n++
		seen.Put(ip, w)
		return w.n <= limit
	}
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if limit <= 0 || allow(clientIP(c)) {
				return next(c)
			}
			err := model.NewError(model.CodeRateLimited, "too many requests", nil)
			if c.Request().URL.Path == "/count" { // 수집은 본문 없이 상태 코드만 응답한다
				c.Response().Header().Set("Access-Control-Allow-Origin", "*")
				return c.NoContent(handlers.StatusOf(err))
			}
			return handlers.WriteError(c, err)
		}
	}
}
