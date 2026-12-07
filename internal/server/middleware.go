package server

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"sync/atomic"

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
			id := newRequestID()
			r := c.Request()
			ctx := ctxs.WithRequestID(r.Context(), id)
			c.SetRequest(r.WithContext(ctx))
			c.Response().Header().Set("X-Request-ID", id)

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

var fallbackSeq atomic.Uint64

// newRequestID 는 16 자리 16진수 요청 ID 를 만든다. 난수를 얻지 못하면 순번을 쓴다.
func newRequestID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		binary.BigEndian.PutUint64(b[:], fallbackSeq.Add(1))
	}
	return hex.EncodeToString(b[:])
}
