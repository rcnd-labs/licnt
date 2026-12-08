package stats

import (
	"time"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

const (
	defaultDays = 7    // 기간을 생략하면 오늘 포함 7일
	maxDays     = 3660 // 한 번에 조회할 수 있는 기간 (응답 크기를 제한한다)
	hourUnitMax = 2    // 이 일수 이하이면 추이를 시간 단위로 낸다
)

// period 는 사이트 시간대의 날짜 [first, last] 이다. 두 값은 그 날의 0시이다.
type period struct {
	first, last time.Time
}

func badRequest(msg string) error { return model.NewError(model.CodeBadRequest, msg, nil) }

// location 은 사이트의 시간대이다. 읽을 수 없으면 UTC 이다.
func location(site model.Site) *time.Location {
	loc, err := time.LoadLocation(site.Timezone)
	if err != nil {
		return time.UTC
	}
	return loc
}

func midnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// newPeriod 는 from, to(YYYY-MM-DD, 비우면 기본값)를 해석한다.
func newPeriod(now time.Time, loc *time.Location, from, to string) (period, error) {
	p := period{last: midnight(now.In(loc))}
	var err error
	if to != "" {
		if p.last, err = time.ParseInLocation(time.DateOnly, to, loc); err != nil {
			return p, badRequest("to must be YYYY-MM-DD")
		}
	}
	p.first = p.last.AddDate(0, 0, -(defaultDays - 1))
	if from != "" {
		if p.first, err = time.ParseInLocation(time.DateOnly, from, loc); err != nil {
			return p, badRequest("from must be YYYY-MM-DD")
		}
	}
	if p.first.After(p.last) {
		return p, badRequest("from must not be after to")
	}
	if p.first.Before(p.last.AddDate(0, 0, -(maxDays - 1))) {
		return p, badRequest("period is too long")
	}
	return p, nil
}

// bounds 는 시간 단위 집계를 읽는 범위 [from, to) 이다.
func (p period) bounds() (from, to time.Time) { return p.first, p.last.AddDate(0, 0, 1) }

// contains 는 UTC 정시(Unix 초)의 집계가 이 기간이면 참이다. DB 조회 조건과 같다.
func (p period) contains(hour int64) bool {
	from, to := p.bounds()
	return hour >= from.Unix() && hour < to.Unix()
}

func (p period) hourly() bool { return !p.first.Before(p.last.AddDate(0, 0, -(hourUnitMax - 1))) }
