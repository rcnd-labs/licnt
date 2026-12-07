package server

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

// checkHealth 는 상태 확인(CheckHealth)에 응답한다. 복원이 끝나고 DB 에 접근할 수 있어야 정상이다.
// 응답에는 내부 정보(경로, 오류 원문)를 넣지 않는다.
func (h *handlers) checkHealth(c *echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	if h.health != nil {
		if err := h.health(c.Request().Context()); err != nil {
			return c.JSONBlob(http.StatusServiceUnavailable, []byte(`{"status":"unavailable"}`+"\n"))
		}
	}
	return c.JSONBlob(http.StatusOK, []byte(`{"status":"ok"}`+"\n"))
}
