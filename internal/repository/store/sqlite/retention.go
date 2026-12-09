package sqlite

import (
	"context"
	"errors"
	"time"

	"github.com/gtcheols/rcnd-common/dbs"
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

type firstRow struct {
	Hour int64 `db:"hour"`
}

// GetFirstHour 는 from 부터의 가장 이른 시간 집계의 시각이다. 없으면 found 가 거짓이다.
func (q *queries) GetFirstHour(ctx context.Context, siteID string, from time.Time) (time.Time, bool, error) {
	r, err := dbs.SelectOne[firstRow](ctx, q.db,
		`SELECT hour FROM page_stat WHERE site_id = :site AND hour >= :from ORDER BY hour LIMIT 1`,
		dbs.P{"site": siteID, "from": from.Unix()})
	if errors.Is(err, dbs.ErrNotFound) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	return time.Unix(r.Hour, 0).UTC(), true, nil
}

// CompactStats 는 [from, to) 의 시간 집계를 경로별로 at 한 행에 합치고 지운 행 수를 돌려준다.
// at 은 범위 안의 시각이어야 한다. 트랜잭션 안에서 부른다.
func (q *queries) CompactStats(ctx context.Context, siteID string, from, to, at time.Time) (int, error) {
	p := dbs.P{"site": siteID, "from": from.Unix(), "to": to.Unix(), "at": at.Unix()}
	if _, err := dbs.Exec(ctx, q.db, `
		INSERT INTO page_stat (site_id, path, is_event, hour, views, visits)
		SELECT site_id, path, is_event, :at, sum(views), sum(visits) FROM page_stat
		WHERE site_id = :site AND hour >= :from AND hour < :to AND hour <> :at
		GROUP BY site_id, path, is_event
		ON CONFLICT(site_id, path, is_event, hour) DO UPDATE SET
		    views = views + excluded.views, visits = visits + excluded.visits`, p); err != nil {
		return 0, err
	}
	n, err := dbs.Exec(ctx, q.db, `DELETE FROM page_stat WHERE site_id = :site AND hour >= :from AND hour < :to AND hour <> :at`, p)
	return int(n.RowsAffected), err
}

// DeletePathDimsBefore 는 beforeDay 앞의 페이지별 항목 집계를 limit 행까지 지운다. 사이트 전체 행은 남긴다.
func (q *queries) DeletePathDimsBefore(ctx context.Context, siteID, beforeDay string, limit int) (int, error) {
	n, err := dbs.Exec(ctx, q.db, `
		DELETE FROM dim_stat WHERE (site_id, kind, path, day, value) IN (
		    SELECT site_id, kind, path, day, value FROM dim_stat WHERE site_id = :site AND path <> '' AND day < :day LIMIT :limit)`,
		dbs.P{"site": siteID, "day": beforeDay, "limit": limit})
	return int(n.RowsAffected), err
}
