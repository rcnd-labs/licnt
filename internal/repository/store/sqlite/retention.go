package sqlite

import (
	"context"
	"time"

	"github.com/rcnd-labs/rcnd-common/dbs"
)

// DeleteStatsBefore 는 보관 기간이 지난 시간 집계와 항목 집계를 limit 행까지 지운다.
func (q *queries) DeleteStatsBefore(ctx context.Context, siteID string, before time.Time, beforeDay string, limit int) (int, error) {
	deleted := 0
	for _, stmt := range []string{
		`DELETE FROM page_stat WHERE (site_id, path, is_event, hour) IN (
		    SELECT site_id, path, is_event, hour FROM page_stat WHERE site_id = :site AND hour < :hour LIMIT :limit)`,
		`DELETE FROM dim_stat WHERE (site_id, kind, path, day, value) IN (
		    SELECT site_id, kind, path, day, value FROM dim_stat WHERE site_id = :site AND day < :day LIMIT :limit)`,
	} {
		if deleted >= limit {
			break
		}
		n, err := dbs.Exec(ctx, q.db, stmt, dbs.P{"site": siteID, "hour": before.Unix(), "day": beforeDay, "limit": limit - deleted})
		if err != nil {
			return deleted, err
		}
		deleted += int(n.RowsAffected)
	}
	return deleted, nil
}
