package model

import "time"

// GetSite 는 측정 대상 사이트와 그 설정이다.
type Site struct {
	SiteID           string
	SiteCode         string
	Name             string
	Domain           string
	Timezone         string
	RetentionDays    int
	CounterEnabled   bool
	RestrictDomain   bool
	ExcludeLocalhost bool
	ExcludedIPs      []string
	CreatedAt        time.Time
}

// HitReq 은 수집 요청에서 뽑은 히트이다. 경로와 유입 경로는 아직 정규화하지 않은 값이다.
type HitReq struct {
	SiteCode    string
	Path        string // 이벤트이면 이벤트 이름
	Event       bool
	Referrer    string
	Query       string // 페이지 URL 의 쿼리 문자열. 캠페인 값만 뽑고 버린다
	ScreenWidth int

	// 요청 헤더에서 얻는 값
	IP             Private
	UserAgent      Private
	AcceptLanguage string
	Origin         string // Origin 헤더, 없으면 Referer
	Prefetch       bool   // 미리 읽기·미리 렌더링 요청
}
