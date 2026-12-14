package hit

import (
	"context"
	"time"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

// 플러시 한 번에 정리하는 행의 상한. (남은 것은 다음 플러시에서 한다. 하루치 합치기는 나누지 않아 넘을 수 있다)
const cleanupLimit = 5000

// cleanup 은 사이트마다 하루 한 번 집계를 정리한다. "하루"는 사이트 시간대의 날짜이다.
// 보관 기간이 지난 집계를 지우고, 상세 보관 기간이 지난 시간 집계는 합치고 페이지별 항목 집계는 지운다.
func (h *Recorder) cleanup(ctx context.Context, tx store.Tx) error {
	sites, err := tx.SelectSites(ctx)
	if err != nil {
		return err
	}
	now := h.opts.Clock.Now()
	budget := cleanupLimit
	var gate *string // 보관을 기다리는 가장 이른 달. 정리할 사이트가 있을 때 한 번만 구한다
	for _, s := range sites {
		if budget <= 0 {
			break
		}
		loc, err := time.LoadLocation(s.Timezone)
		if err != nil {
			loc = time.UTC
		}
		y, m, d := now.In(loc).Date()
		today := time.Date(y, m, d, 0, 0, 0, 0, loc)
		if s.CleanedDay == today.Format(time.DateOnly) {
			continue
		}
		if gate == nil {
			g, err := h.archiveGate(ctx, tx)
			if err != nil {
				return err
			}
			gate = &g
		}
		if err := h.cleanupSite(ctx, tx, s, today, *gate, &budget); err != nil {
			return err
		}
	}
	return nil
}

// cleanupSite 는 사이트 하나를 budget 안에서 정리하고 진행을 기록한다. 다 마쳤을 때만 오늘을 기록한다.
// gate 는 보관을 기다리는 가장 이른 달(YYYY-MM)이고, 보관하지 않으면 빈 값이다.
func (h *Recorder) cleanupSite(ctx context.Context, tx store.Tx, s model.Site, today time.Time, gate string, budget *int) error {
	if s.RetentionDays > 0 {
		first := today.AddDate(0, 0, -s.RetentionDays)
		n, err := tx.DeleteStatsBefore(ctx, s.SiteID, first, first.Format(time.DateOnly), *budget)
		if err != nil {
			return err
		}
		if *budget -= n; *budget <= 0 {
			return nil
		}
	}

	cutoff := today.AddDate(0, 0, -h.opts.DetailRetentionDays)
	if gate != "" { // 보관하지 않은 달은 합치지 않는다. 그 달의 1일이 더 앞이면 그날까지만 합친다
		if m, err := time.ParseInLocation(monthLayout, gate, today.Location()); err == nil && m.Before(cutoff) {
			cutoff = m
		}
	}
	detailFrom, done, err := h.compact(ctx, tx, s, cutoff, budget)
	if err != nil {
		return err
	}
	cleaned := s.CleanedDay
	if done {
		cleaned = today.Format(time.DateOnly)
	}
	return tx.UpdateCleanup(ctx, s.SiteID, cleaned, detailFrom)
}

// compact 는 cutoff(사이트 시간대의 0시) 앞의 상세 집계를 줄인다. 새 DetailFrom 과, 남은 일이 없는지를 돌려준다.
func (h *Recorder) compact(ctx context.Context, tx store.Tx, s model.Site, cutoff time.Time, budget *int) (string, bool, error) {
	loc := cutoff.Location()
	detailFrom := s.DetailFrom
	var from time.Time
	if detailFrom != "" {
		var err error
		if from, err = time.ParseInLocation(time.DateOnly, detailFrom, loc); err != nil {
			return "", false, err
		}
	}
	for {
		hour, found, err := tx.GetFirstHour(ctx, s.SiteID, from)
		if err != nil {
			return "", false, err
		}
		if !found || !hour.Before(cutoff) {
			break
		}
		if *budget <= 0 {
			return detailFrom, false, nil
		}
		y, m, d := hour.In(loc).Date()
		day := time.Date(y, m, d, 0, 0, 0, 0, loc)
		next := time.Date(y, m, d+1, 0, 0, 0, 0, loc)
		// 정오(UTC 정시로 내림)에 둔다. 시간대를 조금 바꿔도 날짜가 유지된다.
		at := time.Date(y, m, d, 12, 0, 0, 0, loc).UTC().Truncate(time.Hour)
		n, err := tx.CompactStats(ctx, s.SiteID, day, next, at)
		if err != nil {
			return "", false, err
		}
		*budget -= n
		from, detailFrom = next, next.Format(time.DateOnly)
	}
	if *budget <= 0 {
		return detailFrom, false, nil
	}
	n, err := tx.DeletePathDimsBefore(ctx, s.SiteID, cutoff.Format(time.DateOnly), *budget)
	if err != nil {
		return "", false, err
	}
	*budget -= n
	return detailFrom, *budget > 0, nil
}
