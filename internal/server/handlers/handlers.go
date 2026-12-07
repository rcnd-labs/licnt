// Package handlers 는 licnt 의 HTTP 핸들러이다. 요청을 읽어 service 를 부르고 응답으로 바꾼다.
// 라우팅, 미들웨어, 오류 처리기는 부모 패키지 server 가 맡으며, 이 패키지는 server 를 import 하지 않는다.
package handlers

import (
	"context"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

// DefaultMaxBodyBytes 는 수집 요청 본문의 기본 상한이다.
const DefaultMaxBodyBytes = 4096

// Collector 는 수집 요청의 히트를 받는다. *hit.Recorder 가 구현한다.
type Collector interface {
	Record(ctx context.Context, in model.HitReq) error
}

// Deps 는 핸들러가 쓰는 의존성이다.
type Deps struct {
	Collector    Collector
	Health       func(ctx context.Context) error // 복원이 끝나고 DB 에 접근할 수 있으면 nil. 비우면 항상 정상
	MaxBodyBytes int64                           // 수집 요청 본문 상한. 0 은 기본값
}

// Handlers 는 licnt 의 핸들러 묶음이다. 라우터가 메서드를 경로에 연결한다.
type Handlers struct {
	collector Collector
	health    func(ctx context.Context) error
	maxBody   int64
}

// New 는 핸들러 묶음을 만든다.
func New(d Deps) *Handlers {
	if d.MaxBodyBytes <= 0 {
		d.MaxBodyBytes = DefaultMaxBodyBytes
	}
	return &Handlers{collector: d.Collector, health: d.Health, maxBody: d.MaxBodyBytes}
}
