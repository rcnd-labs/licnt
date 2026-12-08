package hit

import (
	"context"
	"time"

	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

// 플러시 한 번에 지우는 보관 기간 지난 집계 행의 상한. (남은 것은 다음 플러시에서 지운다)
const expiredStatsLimit = 5000

// prune 은 사이트마다 보관 기간이 지난 집계를 지운다.
// 사이트 시간대로 오늘에서 보관 일수를 뺀 날부터 남긴다. 누적 카운터는 남는다.
func (h *Recorder) prune(ctx context.Context, tx store.Tx) error {
	sites, err := tx.SelectSites(ctx)
	if err != nil {
		return err
	}
	now := h.opts.Clock.Now()
	budget := expiredStatsLimit
	for _, s := range sites {
		if budget <= 0 {
			break
		}
		if s.RetentionDays <= 0 {
			continue
		}
		loc, err := time.LoadLocation(s.Timezone)
		if err != nil {
			loc = time.UTC
		}
		y, m, d := now.In(loc).Date()
		first := time.Date(y, m, d-s.RetentionDays, 0, 0, 0, 0, loc)
		n, err := tx.DeleteStatsBefore(ctx, s.SiteID, first, first.Format(time.DateOnly), budget)
		if err != nil {
			return err
		}
		budget -= n
	}
	return nil
}
