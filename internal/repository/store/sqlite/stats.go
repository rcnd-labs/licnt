package sqlite

import (
	"context"
	"errors"
	"time"

	"github.com/gtcheols/rcnd-common/dbs"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

type changesRow struct {
	N int64 `db:"n"`
}

// totalChanges 는 이 연결이 지금까지 바꾼 행 수이다. 트랜잭션이 행을 바꿨는지 알기 위해 쓴다.
func (q *queries) totalChanges(ctx context.Context) (int64, error) {
	r, err := dbs.SelectOne[changesRow](ctx, q.db, `SELECT total_changes() AS n`, nil)
	return r.N, err
}

type hourRow struct {
	Hour   int64 `db:"hour"`
	Views  int64 `db:"views"`
	Visits int64 `db:"visits"`
}

// SelectSeries 는 [From, To) 의 시간 단위 집계를 시간 순으로 읽는다.
func (q *queries) SelectSeries(ctx context.Context, qry model.Query) ([]model.HourRow, error) {
	rows, err := dbs.Select[hourRow](ctx, q.db, `
		SELECT hour, views, visits FROM page_stat
		WHERE site_id = :site AND path = :path AND is_event = :ev AND hour >= :from AND hour < :to
		ORDER BY hour`,
		dbs.P{"site": qry.SiteID, "path": qry.Path, "ev": b2i(qry.IsEvent), "from": qry.From.Unix(), "to": qry.To.Unix()})
	if err != nil {
		return nil, err
	}
	out := make([]model.HourRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, model.HourRow{Hour: time.Unix(r.Hour, 0).UTC(), Count: model.Count{Views: r.Views, Visits: r.Visits}})
	}
	return out, nil
}

type countRow struct {
	Views  int64 `db:"views"`
	Visits int64 `db:"visits"`
}

// GetTotal 은 누적 카운터를 읽는다. 행이 없으면 0 이다.
func (q *queries) GetTotal(ctx context.Context, siteID, path string) (model.Count, error) {
	r, err := dbs.SelectOne[countRow](ctx, q.db, `SELECT views, visits FROM total_counter WHERE site_id = :site AND path = :path`,
		dbs.P{"site": siteID, "path": path})
	if errors.Is(err, dbs.ErrNotFound) {
		return model.Count{}, nil
	}
	if err != nil {
		return model.Count{}, err
	}
	return model.Count{Views: r.Views, Visits: r.Visits}, nil
}

// ApplyDelta 는 집계를 더한다. 같은 키가 있으면 값을 합친다.
func (q *queries) ApplyDelta(ctx context.Context, d model.Delta) error {
	for k, c := range d.Pages {
		if _, err := dbs.Exec(ctx, q.db, `
			INSERT INTO page_stat (site_id, path, is_event, hour, views, visits) VALUES (:site, :path, :ev, :hour, :views, :visits)
			ON CONFLICT(site_id, path, is_event, hour) DO UPDATE SET
			    views = views + excluded.views, visits = visits + excluded.visits`,
			dbs.P{"site": k.SiteID, "path": k.Path, "ev": b2i(k.IsEvent), "hour": k.Hour, "views": c.Views, "visits": c.Visits}); err != nil {
			return err
		}
	}
	for k, c := range d.Totals {
		if _, err := dbs.Exec(ctx, q.db, `
			INSERT INTO total_counter (site_id, path, views, visits) VALUES (:site, :path, :views, :visits)
			ON CONFLICT(site_id, path) DO UPDATE SET
			    views = views + excluded.views, visits = visits + excluded.visits`,
			dbs.P{"site": k.SiteID, "path": k.Path, "views": c.Views, "visits": c.Visits}); err != nil {
			return err
		}
	}
	return nil
}
