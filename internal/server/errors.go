package server

import (
	"net/http"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

// statusOf 는 오류를 HTTP 상태 코드로 바꾼다. 03 의 "응답 코드" 표를 따르며,
// 코드가 없는 오류는 500 이다. (원문은 응답에 넣지 않는다)
func statusOf(err error) int {
	switch model.CodeOf(err) {
	case model.CodeBadRequest:
		return http.StatusBadRequest
	case model.CodeSiteNotFound:
		return http.StatusNotFound
	case model.CodePayloadTooLarge:
		return http.StatusRequestEntityTooLarge
	case model.CodeNotWriter, model.CodeReplicationFailed, model.CodeStoreUnavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}
