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
		out = append(out, model.HourRow{Hour: time.Unix(r.Hour, 0).UTC(), Views: r.Views, Visits: r.Visits})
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
	for k, c := range d.Dims {
		if _, err := dbs.Exec(ctx, q.db, `
			INSERT INTO dim_stat (site_id, kind, path, day, value, views, visits)
			VALUES (:site, :kind, :path, :day, :value, :views, :visits)
			ON CONFLICT(site_id, kind, path, day, value) DO UPDATE SET
			    views = views + excluded.views, visits = visits + excluded.visits`,
			dbs.P{"site": k.SiteID, "kind": string(k.Kind), "path": k.Path, "day": k.Day, "value": k.Value,
				"views": c.Views, "visits": c.Visits}); err != nil {
			return err
		}
	}
	return nil
}

type nRow struct {
	N int `db:"n"`
}

// ExistsPath 는 사이트에 그 경로의 집계가 있는지 알려 준다.
func (q *queries) ExistsPath(ctx context.Context, siteID, path string, event bool) (bool, error) {
	r, err := dbs.SelectOne[nRow](ctx, q.db, `
		SELECT EXISTS(SELECT 1 FROM page_stat WHERE site_id = :site AND path = :path AND is_event = :ev) AS n`,
		dbs.P{"site": siteID, "path": path, "ev": b2i(event)})
	return r.N != 0, err
}

// CountPaths 는 사이트의 서로 다른 경로 수이다.
func (q *queries) CountPaths(ctx context.Context, siteID string, event bool) (int, error) {
	r, err := dbs.SelectOne[nRow](ctx, q.db, `
		SELECT count(DISTINCT path) AS n FROM page_stat WHERE site_id = :site AND is_event = :ev AND path <> ''`,
		dbs.P{"site": siteID, "ev": b2i(event)})
	return r.N, err
}

type pathRow struct {
	Path   string `db:"path"`
	Views  int64  `db:"views"`
	Visits int64  `db:"visits"`
}

// SelectPaths 는 [From, To) 의 경로별 합계를 읽는다. 정렬과 자르기는 호출한 쪽이 한다. (미반영분을 합친 뒤에)
func (q *queries) SelectPaths(ctx context.Context, qry model.Query) ([]model.PathRow, error) {
	rows, err := dbs.Select[pathRow](ctx, q.db, `
		SELECT path, sum(views) AS views, sum(visits) AS visits FROM page_stat
		WHERE site_id = :site AND is_event = :ev AND path <> '' AND hour >= :from AND hour < :to
		GROUP BY path`,
		dbs.P{"site": qry.SiteID, "ev": b2i(qry.IsEvent), "from": qry.From.Unix(), "to": qry.To.Unix()})
	if err != nil {
		return nil, err
	}
	out := make([]model.PathRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, model.PathRow{Path: r.Path, Views: r.Views, Visits: r.Visits})
	}
	return out, nil
}

type valueRow struct {
	Value  string `db:"value"`
	Views  int64  `db:"views"`
	Visits int64  `db:"visits"`
}

// SelectDimension 은 기간의 항목 값별 합계를 읽는다.
func (q *queries) SelectDimension(ctx context.Context, qry model.DimQuery) ([]model.ValueRow, error) {
	rows, err := dbs.Select[valueRow](ctx, q.db, `
		SELECT value, sum(views) AS views, sum(visits) AS visits FROM dim_stat
		WHERE site_id = :site AND kind = :kind AND path = :path AND day >= :from AND day <= :to
		GROUP BY value`,
		dbs.P{"site": qry.SiteID, "kind": string(qry.Kind), "path": qry.Path, "from": qry.FromDay, "to": qry.ToDay})
	if err != nil {
		return nil, err
	}
	out := make([]model.ValueRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, model.ValueRow{Value: r.Value, Views: r.Views, Visits: r.Visits})
	}
	return out, nil
}

type exportRow struct {
	Path    string `db:"path"`
	IsEvent int    `db:"is_event"`
	Hour    int64  `db:"hour"`
	Views   int64  `db:"views"`
	Visits  int64  `db:"visits"`
}

// SelectPageRows 는 [From, To) 의 경로·이벤트별 시간 집계를 읽는다. 사이트 전체 행은 뺀다.
// q.Path 가 있으면 그 경로의 페이지뷰만 읽는다.
func (q *queries) SelectPageRows(ctx context.Context, qry model.Query) ([]model.PageRow, error) {
	rows, err := dbs.Select[exportRow](ctx, q.db, `
		SELECT path, is_event, hour, views, visits FROM page_stat
		WHERE site_id = :site AND path <> '' AND hour >= :from AND hour < :to
		  AND (:path = '' OR (path = :path AND is_event = 0))`,
		dbs.P{"site": qry.SiteID, "path": qry.Path, "from": qry.From.Unix(), "to": qry.To.Unix()})
	if err != nil {
		return nil, err
	}
	out := make([]model.PageRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, model.PageRow{Path: r.Path, IsEvent: r.IsEvent != 0, Hour: time.Unix(r.Hour, 0).UTC(),
			Count: model.Count{Views: r.Views, Visits: r.Visits}})
	}
	return out, nil
}
