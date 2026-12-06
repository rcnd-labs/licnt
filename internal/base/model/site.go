package model

import "time"

// Site 는 측정 대상 사이트와 그 설정이다.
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

// HitInput 은 수집 요청에서 뽑은 히트이다. 경로는 아직 정규화하지 않은 값이다.
type HitInput struct {
	SiteCode string
	Path     string // 이벤트이면 이벤트 이름
	Event    bool
}
