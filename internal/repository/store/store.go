// Package store 는 저장 인터페이스(DAO)를 정의한다. 업무 규칙은 담지 않는다.
package store

import (
	"context"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

// SiteReader 는 사이트를 읽는다. 없는 사이트는 model.ErrSiteNotFound 이다.
type SiteReader interface {
	GetSite(ctx context.Context, siteID string) (model.Site, error)
	GetSiteByCode(ctx context.Context, code string) (model.Site, error)
	SelectSites(ctx context.Context) ([]model.Site, error)
}

// SiteWriter 는 사이트를 쓴다.
type SiteWriter interface {
	UpsertSite(ctx context.Context, s model.Site) error
}

// StatsReader 는 집계를 읽는다.
type StatsReader interface {
	SelectSeries(ctx context.Context, q model.Query) ([]model.HourRow, error)
	GetTotal(ctx context.Context, siteID, path string) (model.Count, error)
}

// StatsWriter 는 집계를 쓴다.
type StatsWriter interface {
	ApplyDelta(ctx context.Context, d model.Delta) error
}

// Reader 는 쓰기 메서드가 없는 읽기 전용 접근이다.
type Reader interface {
	SiteReader
	StatsReader
}

// Tx 는 트랜잭션 안의 읽기와 쓰기이다.
type Tx interface {
	Reader
	SiteWriter
	StatsWriter
}

// Store 는 repository 와 runner 만 다룬다.
type Store interface {
	Reader() Reader
	// RunTx 는 fn 을 트랜잭션으로 실행한다. changed 는 fn 이 행을 바꿨으면 참이다. (커밋하지 못했으면 거짓)
	RunTx(ctx context.Context, fn func(ctx context.Context, tx Tx) error) (changed bool, err error)
	Ping(ctx context.Context) error
	Close() error
}
