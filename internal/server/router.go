// Package server 는 licnt 의 HTTP 계층이다. 라우팅, 미들웨어, 핸들러, 오류 응답을 담는다.
package server

import "net/http"

// New 는 licnt 의 모든 경로를 처리하는 핸들러를 만든다.
func New() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/check", checkHealth)
	return mux
}
