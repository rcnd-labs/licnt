// Package server 는 licnt 의 HTTP 계층이다. 라우팅, 미들웨어, 핸들러, 오류 응답을 담는다.
package server

import (
	"context"
	"net/http"

	"github.com/gtcheols/rcnd-licnt/internal/base/clock"
	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

// DefaultMaxBodyBytes 는 수집 요청 본문의 기본 상한이다.
const DefaultMaxBodyBytes = 4096

// Collector 는 수집 요청의 히트를 받는다. *hit.Recorder 가 구현한다.
type Collector interface {
	Record(ctx context.Context, in model.HitInput) error
}

// Deps 는 server 가 쓰는 의존성이다.
type Deps struct {
	Collector    Collector
	Health       func(ctx context.Context) error // 복원이 끝나고 DB 에 접근할 수 있으면 nil. 비우면 항상 정상
	Clock        clock.Clock                     // 비우면 실제 시계
	MaxBodyBytes int64                           // 수집 요청 본문 상한. 0 은 기본값
}

type handlers struct {
	collector Collector
	health    func(ctx context.Context) error
	maxBody   int64
}

// New 는 licnt 의 모든 경로를 처리하는 핸들러를 만든다.
func New(d Deps) http.Handler {
	if d.Clock == nil {
		d.Clock = clock.System()
	}
	if d.MaxBodyBytes <= 0 {
		d.MaxBodyBytes = DefaultMaxBodyBytes
	}
	h := &handlers{collector: d.Collector, health: d.Health, maxBody: d.MaxBodyBytes}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/check", h.checkHealth)
	mux.HandleFunc("GET /count", h.countHit)
	mux.HandleFunc("POST /count", h.countHit)
	mux.HandleFunc("OPTIONS /count", h.countPreflight)
	return chain(mux, d.Clock)
}
