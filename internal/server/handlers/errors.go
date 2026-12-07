package handlers

import (
	"errors"
	"net/http"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

// StatusOf 는 오류를 HTTP 상태 코드로 바꾼다. 03 의 "응답 코드" 표를 따르며,
// 코드가 없는 오류는 500 이다. (원문은 응답에 넣지 않는다)
func StatusOf(err error) int {
	switch model.CodeOf(err) {
	case model.CodeBadRequest:
		return http.StatusBadRequest
	case model.CodeSiteNotFound:
		return http.StatusNotFound
	case model.CodePayloadTooLarge:
		return http.StatusRequestEntityTooLarge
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
