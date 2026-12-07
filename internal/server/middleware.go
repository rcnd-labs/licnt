package server

import (
	"fmt"

	"github.com/gtcheols/rcnd-common/ctxs"
	"github.com/gtcheols/rcnd-common/logs"
	"github.com/labstack/echo/v5"

	"github.com/gtcheols/rcnd-licnt/internal/base/clock"
)

// observe 는 모든 요청에 요청 ID 를 붙이고, 패닉을 복구하고, 접근 로그를 남긴다. (IP 주소와 쿼리 문자열은 남기지 않는다)
// 라우터 앞(Pre)에서 실행한다.
func observe(clk clock.Clock) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) (err error) {
			// 요청 ID 는 ctxs 가 만든다. 방문자가 보낸 X-Request-ID 헤더는 믿지 않고 읽지 않는다. (공개 수집 경로이므로)
			r := c.Request()
			ctx := ctxs.WithRequestID(r.Context(), "")
			c.SetRequest(r.WithContext(ctx))
			c.Response().Header().Set("X-Request-ID", ctxs.RequestID(ctx))

			start := clk.Now()
			defer func() {
				if rec := recover(); rec != nil {
					logs.ErrorContext(ctx, "panic in handler", "error", fmt.Sprint(rec))
					err = echo.ErrInternalServerError
				}
				_, status := echo.ResolveResponseStatus(c.Response(), err)
				logs.InfoContext(ctx, "access", "method", r.Method, "path", r.URL.Path,
					"status", status, "ms", clk.Now().Sub(start).Milliseconds())
			}()
			return next(c)
		}
	}
}
