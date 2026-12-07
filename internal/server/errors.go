package server

import (
	"github.com/labstack/echo/v5"

	"github.com/gtcheols/rcnd-licnt/internal/server/handlers"
)

// handleError 는 핸들러가 돌려준 오류와 라우터 오류에 상태 코드로만 응답한다. 본문은 없다.
// 핸들러는 자기 오류를 직접 응답하므로 여기에는 주로 404 와 405, 패닉(500)이 온다.
func handleError(c *echo.Context, err error) {
	if resp, _ := echo.UnwrapResponse(c.Response()); resp != nil && resp.Committed {
		return
	}
	_ = c.NoContent(handlers.StatusOf(err))
}
