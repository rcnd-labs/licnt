// Package store 는 저장 인터페이스(DAO)를 정의한다. 업무 규칙은 담지 않는다.
package store

import (
	"context"
	"time"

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
	// DeleteSite 는 사이트와 그 사이트의 집계, 누적 카운터, 방문자 해시, API 토큰을 지운다.
	DeleteSite(ctx context.Context, siteID string) error
	// UpdateCleanup 은 정리 진행(model.Site 의 CleanedDay, DetailFrom)을 기록한다.
	UpdateCleanup(ctx context.Context, siteID, cleanedDay, detailFrom string) error
}

// TokenReader 는 API 토큰을 읽는다.
type TokenReader interface {
	SelectTokens(ctx context.Context) ([]model.Token, error)
	GetTokenByHash(ctx context.Context, hash []byte) (token model.Token, found bool, err error)
}

// TokenWriter 는 API 토큰을 쓴다.
type TokenWriter interface {
	InsertToken(ctx context.Context, t model.Token) error
	// RevokeToken 은 사용 중인 토큰을 폐기한다. 없는 토큰이면 아무것도 바꾸지 않는다.
	RevokeToken(ctx context.Context, tokenID string, at time.Time) error
}

// StatsReader 는 집계를 읽는다.
type StatsReader interface {
	SelectSeries(ctx context.Context, q model.Query) ([]model.HourRow, error)
	GetTotal(ctx context.Context, siteID, path string) (model.Count, error)
	// SelectPaths 는 [From, To) 의 경로별 합계이다. 사이트 전체 행은 뺀다. q.Path 는 쓰지 않는다.
	SelectPaths(ctx context.Context, q model.Query) ([]model.PathRow, error)
	// SelectPageRows 는 [From, To) 의 경로·이벤트별 시간 집계이다. q.Path 가 있으면 그 경로의 페이지뷰만이다.
	SelectPageRows(ctx context.Context, q model.Query) ([]model.PageRow, error)
	// SelectDimension 은 기간의 항목 값별 합계이다.
	SelectDimension(ctx context.Context, q model.DimQuery) ([]model.ValueRow, error)
	// ExistsPath 는 사이트에 그 경로(이벤트이면 이름)의 집계가 있는지 알려 준다.
	ExistsPath(ctx context.Context, siteID, path string, event bool) (bool, error)
	// CountPaths 는 사이트의 서로 다른 경로(이벤트이면 이름) 수이다. 사이트 전체 행은 빼고 센다.
	CountPaths(ctx context.Context, siteID string, event bool) (int, error)
	// ExistsValue 는 그날 사이트 전체의 항목 집계에 그 값이 있는지 알려 준다.
	ExistsValue(ctx context.Context, siteID string, kind model.Kind, day, value string) (bool, error)
	// CountValues 는 그날 사이트 전체의 항목 집계에 있는 서로 다른 값의 수이다.
	CountValues(ctx context.Context, siteID string, kind model.Kind, day string) (int, error)
	// GetFirstHour 는 from 부터의 가장 이른 시간 집계의 시각이다.
	GetFirstHour(ctx context.Context, siteID string, from time.Time) (hour time.Time, found bool, err error)
	// ExportMonth 는 month(YYYY-MM)의 상세 집계를 새 DB 파일 path 에 담고 담은 행 수를 돌려준다.
	// 달은 사이트 시간대의 날짜로 나눈다. 담을 행이 없으면 파일을 만들지 않고 0 이다. 서비스 DB 는 바꾸지 않는다.
	// 다른 DB 파일에 쓰므로 트랜잭션 밖에서 부른다.
	ExportMonth(ctx context.Context, month, path string) (int, error)
	// SelectArchives 는 보관을 마친 달(YYYY-MM)을 이른 달부터 읽는다.
	SelectArchives(ctx context.Context) ([]string, error)
}

// StatsWriter 는 집계를 쓴다.
type StatsWriter interface {
	ApplyDelta(ctx context.Context, d model.Delta) error
	// DeleteStatsBefore 는 사이트의 before 앞 시간 집계와 beforeDay(YYYY-MM-DD) 앞 항목 집계를
	// limit 행까지 지우고 지운 수를 돌려준다. 누적 카운터는 지우지 않는다.
	DeleteStatsBefore(ctx context.Context, siteID string, before time.Time, beforeDay string, limit int) (int, error)
	// CompactStats 는 [from, to) 의 시간 집계를 경로별로 at 한 행에 합치고 지운 행 수를 돌려준다.
	CompactStats(ctx context.Context, siteID string, from, to, at time.Time) (int, error)
	// DeletePathDimsBefore 는 beforeDay 앞의 페이지별 항목 집계를 limit 행까지 지운다.
	DeletePathDimsBefore(ctx context.Context, siteID, beforeDay string, limit int) (int, error)
	// InsertArchive 는 보관을 마친 달을 기록한다. 이미 있으면 바꾸지 않는다.
	InsertArchive(ctx context.Context, month string, at time.Time) error
}

// SessionReader 는 방문 판정 값을 읽는다.
type SessionReader interface {
	// SelectSalts 는 보관 중인 솔트를 새 것부터 읽는다. (현재와 직전)
	SelectSalts(ctx context.Context) ([]model.Salt, error)
	// ExistsVisit 은 hashes 중 하나의 방문이 at 에 아직 유효한지 알려 준다.
	ExistsVisit(ctx context.Context, siteID, path string, event bool, hashes [][]byte, at time.Time) (bool, error)
}

// SessionWriter 는 방문 판정 값을 쓴다.
type SessionWriter interface {
	// InsertSalt 는 새 솔트를 넣고 직전 값보다 오래된 것을 지운다.
	InsertSalt(ctx context.Context, s model.Salt) error
	UpsertVisit(ctx context.Context, v model.Visit) error
	// DeleteExpiredVisits 는 now 에 만료된 방문자 해시를 limit 개까지 지운다.
	DeleteExpiredVisits(ctx context.Context, now time.Time, limit int) error
}

// Reader 는 쓰기 메서드가 없는 읽기 전용 접근이다.
type Reader interface {
	SiteReader
	StatsReader
	SessionReader
	TokenReader
}

// Tx 는 트랜잭션 안의 읽기와 쓰기이다.
type Tx interface {
	Reader
	SiteWriter
	StatsWriter
	SessionWriter
	TokenWriter
}

// Store 는 repository 와 runner 만 다룬다.
type Store interface {
	Reader() Reader
	// RunTx 는 fn 을 트랜잭션으로 실행한다. changed 는 fn 이 행을 바꿨으면 참이다. (커밋하지 못했으면 거짓)
	RunTx(ctx context.Context, fn func(ctx context.Context, tx Tx) error) (changed bool, err error)
	Ping(ctx context.Context) error
	Close() error
}
