package handlers

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

// StatusOf 는 오류를 HTTP 상태 코드로 바꾼다. 03 의 "응답 코드" 표를 따르며,
// 코드가 없는 오류는 500 이다. (원문은 응답에 넣지 않는다)
func StatusOf(err error) int {
	switch model.CodeOf(err) {
	case model.CodeBadRequest:
		return http.StatusBadRequest
	case model.CodeUnauthorized:
		return http.StatusUnauthorized
	case model.CodePermissionDenied:
		return http.StatusForbidden
	case model.CodeSiteNotFound:
		return http.StatusNotFound
	case model.CodePayloadTooLarge:
		return http.StatusRequestEntityTooLarge
	case model.CodeRateLimited:
		return http.StatusTooManyRequests
	case model.CodeNotWriter, model.CodeReplicationFailed, model.CodeStoreUnavailable:
		return http.StatusServiceUnavailable
	}
	// 라우터가 만든 오류(404, 405 등)는 상태 코드를 그대로 쓴다.
	var coded interface{ StatusCode() int }
	if errors.As(err, &coded) && coded.StatusCode() != 0 {
		return coded.StatusCode()
	}
	return http.StatusInternalServerError
}

// HandleError 는 Echo 의 오류 처리기이다. 핸들러가 돌려준 오류, 라우터 오류(404, 405), 복구한 패닉(500)에
// 상태 코드로만 응답한다. 본문은 없다. 핸들러는 자기 오류를 직접 응답하므로 주로 404, 405, 500 이 온다.
func HandleError(c *echo.Context, err error) {
	if resp, _ := echo.UnwrapResponse(c.Response()); resp != nil && resp.Committed {
		return
	}
	_ = c.NoContent(StatusOf(err))
}
