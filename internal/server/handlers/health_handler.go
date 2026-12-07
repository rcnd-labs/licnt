package handlers

import (
	"context"
	"net/http"

	"github.com/labstack/echo/v5"
)

// Health 는 상태 확인(운영) 핸들러이다.
type Health struct {
	check func(ctx context.Context) error // 복원이 끝나고 DB 에 접근할 수 있으면 nil. 비우면 항상 정상
}

// NewHealth 는 상태 확인 핸들러를 만든다.
func NewHealth(check func(ctx context.Context) error) *Health {
	return &Health{check: check}
}

// CheckHealth 는 상태 확인에 응답한다. 복원이 끝나고 DB 에 접근할 수 있어야 정상이다.
// 응답에는 내부 정보(경로, 오류 원문)를 넣지 않는다.
func (h *Health) CheckHealth(c *echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	if h.check != nil {
		if err := h.check(c.Request().Context()); err != nil {
			return c.JSONBlob(http.StatusServiceUnavailable, []byte(`{"status":"unavailable"}`+"\n"))
		}
	}
	return c.JSONBlob(http.StatusOK, []byte(`{"status":"ok"}`+"\n"))
}
