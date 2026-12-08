package model

import "time"

// Count 는 페이지뷰와 방문 수이다.
type Count struct {
	Views  int64
	Visits int64
}

// PageKey 는 시간 단위 집계의 키이다. Path 가 빈 값이면 사이트 전체이다.
type PageKey struct {
	SiteID  string
	Path    string
	IsEvent bool
	Hour    int64 // UTC 정시의 Unix 초
}

// TotalKey 는 누적 카운터의 키이다. Path 가 빈 값이면 사이트 전체이다.
type TotalKey struct {
	SiteID string
	Path   string
}

// Delta 는 DB 에 더할 집계이다.
type Delta struct {
	Pages  map[PageKey]Count
	Totals map[TotalKey]Count
	Dims   map[DimKey]Count
}

// IsEmpty 는 더할 것이 없으면 참이다.
func (d Delta) IsEmpty() bool { return len(d.Pages) == 0 && len(d.Totals) == 0 && len(d.Dims) == 0 }

// Query 는 시간 단위 집계의 조회 조건이다. 시각은 [From, To) 이다.
type Query struct {
	SiteID  string
	Path    string // 빈 값이면 사이트 전체
	IsEvent bool
	From    time.Time
	To      time.Time
}

// HourRow 는 한 시간의 집계이다.
type HourRow struct {
	Hour time.Time
	Count
}

// DimQuery 는 항목 집계의 조회 조건이다. 날짜는 사이트 시간대의 YYYY-MM-DD 이며 양끝을 포함한다.
type DimQuery struct {
	SiteID  string
	Path    string // 빈 값이면 사이트 전체
	Kind    Kind
	FromDay string
	ToDay   string
}

// PathRow 는 경로(이벤트이면 이름) 하나의 합계이다.
type PathRow struct {
	Path string
	Count
}

// ValueRow 는 항목 값 하나의 합계이다.
type ValueRow struct {
	Value string
	Count
}

// RepositoryStatus 는 데이터 계층의 상태이다.
type RepositoryStatus struct {
	Ready             bool
	Writer            bool
	ReplicationOK     bool
	LastReplicationAt time.Time
	DBSizeBytes       int64
}

// BufferStatus 는 히트 버퍼의 상태이다.
type BufferStatus struct {
	Buffered    int
	Dropped     int64 // 기동 이후 버린 히트
	LastFlushAt time.Time
	FlushOK     bool
}

// PageRow 는 경로(이벤트이면 이름) 하나의 한 시간 집계이다.
type PageRow struct {
	Path    string
	IsEvent bool
	Hour    time.Time
	Count
}

// ExportRow 는 내보내는 한 줄이다. Date 는 사이트 시간대의 YYYY-MM-DD 이다.
type ExportRow struct {
	Date    string
	Path    string
	IsEvent bool
	Count
}
