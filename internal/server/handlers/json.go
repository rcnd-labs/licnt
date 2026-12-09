package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/rcnd-labs/rcnd-common/ctxs"
	"github.com/rcnd-labs/rcnd-common/logs"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

// maxJSONBytes 는 관리·인증 요청 본문의 상한이다.
const maxJSONBytes = 16 << 10

type errorBody struct {
	Code      model.Code `json:"code"`
	Message   string     `json:"message"`
	RequestID string     `json:"request_id"`
}

// WriteError 는 API(`/v1`, `/counter`)의 오류를 본문과 함께 응답한다.
// 코드가 없는 오류의 원문은 응답에 넣지 않고 로그에만 남긴다.
func WriteError(c *echo.Context, err error) error {
	ctx := c.Request().Context()
	body := errorBody{Code: model.CodeOf(err), Message: "internal error", RequestID: ctxs.RequestID(ctx)}
	if e, ok := errors.AsType[*model.Error](err); ok {
		body.Message = e.Message
	}
	status := StatusOf(err)
	if status >= http.StatusInternalServerError {
		logs.ErrorContext(ctx, "request failed", "error", err.Error())
	}
	return c.JSON(status, body)
}

// readJSON 은 JSON 본문 하나를 읽는다. 모르는 항목은 거부한다. (오타가 조용히 무시되지 않게 함)
func readJSON(c *echo.Context, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(c.Response(), c.Request().Body, maxJSONBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return model.NewError(model.CodePayloadTooLarge, "payload too large", err)
		}
		return model.NewError(model.CodeBadRequest, "invalid json body", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return model.NewError(model.CodeBadRequest, "invalid json body", err)
	}
	return nil
}
