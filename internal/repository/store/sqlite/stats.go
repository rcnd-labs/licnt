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

// scope 는 읽기의 사이트와 경로를 번호로 바꾼다. 없는 사이트나 경로는 found 가 거짓이고, 그 조회의 결과는 비어 있다.
func (q *queries) scope(ctx context.Context, siteID, path string) (site, pathID int64, found bool, err error) {
	site, found, err = q.findSite(ctx, siteID)
	if err != nil || !found {
		return 0, 0, false, err
	}
	pathID, found, err = q.findPath(ctx, site, path)
	return site, pathID, found, err
}

type hourRow struct {
	Hour   int64 `db:"hour"`
	Views  int64 `db:"views"`
	Visits int64 `db:"visits"`
}

// SelectSeries 는 [From, To) 의 시간 단위 집계를 시간 순으로 읽는다.
func (q *queries) SelectSeries(ctx context.Context, qry model.Query) ([]model.HourRow, error) {
	site, path, found, err := q.scope(ctx, qry.SiteID, qry.Path)
	if err != nil || !found {
		return []model.HourRow{}, err
	}
	rows, err := dbs.Select[hourRow](ctx, q.db, `
		SELECT hour, views, visits FROM page_stat
		WHERE site_no = :site AND path_id = :path AND is_event = :ev AND hour >= :from AND hour < :to
		ORDER BY hour`,
		dbs.P{"site": site, "path": path, "ev": b2i(qry.IsEvent), "from": qry.From.Unix(), "to": qry.To.Unix()})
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
	site, pathID, found, err := q.scope(ctx, siteID, path)
	if err != nil || !found {
		return model.Count{}, err
	}
	r, err := dbs.SelectOne[countRow](ctx, q.db, `SELECT views, visits FROM total_counter WHERE site_no = :site AND path_id = :path`,
		dbs.P{"site": site, "path": pathID})
	if errors.Is(err, dbs.ErrNotFound) {
		return model.Count{}, nil
	}
	if err != nil {
		return model.Count{}, err
	}
	return model.Count{Views: r.Views, Visits: r.Visits}, nil
}

// ApplyDelta 는 집계를 더한다. 같은 키가 있으면 값을 합친다. 없는 사이트의 집계는 오류이다.
func (q *queries) ApplyDelta(ctx context.Context, d model.Delta) error {
	for k, c := range d.Pages {
		site, err := q.mustSite(ctx, k.SiteID)
		if err != nil {
			return err
		}
		path, err := q.pathID(ctx, site, k.Path)
		if err != nil {
			return err
		}
		if _, err := dbs.Exec(ctx, q.db, `
			INSERT INTO page_stat (site_no, path_id, is_event, hour, views, visits) VALUES (:site, :path, :ev, :hour, :views, :visits)
			ON CONFLICT(site_no, path_id, is_event, hour) DO UPDATE SET
			    views = views + excluded.views, visits = visits + excluded.visits`,
			dbs.P{"site": site, "path": path, "ev": b2i(k.IsEvent), "hour": k.Hour, "views": c.Views, "visits": c.Visits}); err != nil {
			return err
		}
	}
	for k, c := range d.Totals {
		site, err := q.mustSite(ctx, k.SiteID)
		if err != nil {
			return err
		}
		path, err := q.pathID(ctx, site, k.Path)
		if err != nil {
			return err
		}
		if _, err := dbs.Exec(ctx, q.db, `
			INSERT INTO total_counter (site_no, path_id, views, visits) VALUES (:site, :path, :views, :visits)
			ON CONFLICT(site_no, path_id) DO UPDATE SET
			    views = views + excluded.views, visits = visits + excluded.visits`,
			dbs.P{"site": site, "path": path, "views": c.Views, "visits": c.Visits}); err != nil {
			return err
		}
	}
	for k, c := range d.Dims {
		site, err := q.mustSite(ctx, k.SiteID)
		if err != nil {
			return err
		}
		path, err := q.pathID(ctx, site, k.Path)
		if err != nil {
			return err
		}
		value, err := q.valueID(ctx, k.Value)
		if err != nil {
			return err
		}
		kind, err := kindNo(k.Kind)
		if err != nil {
			return err
		}
		day, err := dayNo(k.Day)
		if err != nil {
			return err
		}
		if _, err := dbs.Exec(ctx, q.db, `
			INSERT INTO dim_stat (site_no, kind, path_id, day, value_id, views, visits)
			VALUES (:site, :kind, :path, :day, :value, :views, :visits)
			ON CONFLICT(site_no, kind, path_id, day, value_id) DO UPDATE SET
			    views = views + excluded.views, visits = visits + excluded.visits`,
			dbs.P{"site": site, "kind": kind, "path": path, "day": day, "value": value,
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
	site, pathID, found, err := q.scope(ctx, siteID, path)
	if err != nil || !found {
		return false, err
	}
	r, err := dbs.SelectOne[nRow](ctx, q.db, `
		SELECT EXISTS(SELECT 1 FROM page_stat WHERE site_no = :site AND path_id = :path AND is_event = :ev) AS n`,
		dbs.P{"site": site, "path": pathID, "ev": b2i(event)})
	return r.N != 0, err
}

// CountPaths 는 사이트의 서로 다른 경로 수이다.
func (q *queries) CountPaths(ctx context.Context, siteID string, event bool) (int, error) {
	site, found, err := q.findSite(ctx, siteID)
	if err != nil || !found {
		return 0, err
	}
	r, err := dbs.SelectOne[nRow](ctx, q.db, `
		SELECT count(DISTINCT path_id) AS n FROM page_stat WHERE site_no = :site AND is_event = :ev AND path_id <> 0`,
		dbs.P{"site": site, "ev": b2i(event)})
	return r.N, err
}

// ExistsValue 는 그날 사이트 전체의 항목 집계에 그 값이 있는지 알려 준다.
func (q *queries) ExistsValue(ctx context.Context, siteID string, kind model.Kind, day, value string) (bool, error) {
	site, found, err := q.findSite(ctx, siteID)
	if err != nil || !found {
		return false, err
	}
	id, found, err := q.findValue(ctx, value)
	if err != nil || !found {
		return false, err
	}
	kn, err := kindNo(kind)
	if err != nil {
		return false, err
	}
	dn, err := dayNo(day)
	if err != nil {
		return false, err
	}
	r, err := dbs.SelectOne[nRow](ctx, q.db, `
		SELECT EXISTS(SELECT 1 FROM dim_stat WHERE site_no = :site AND kind = :kind AND path_id = 0 AND day = :day AND value_id = :value) AS n`,
		dbs.P{"site": site, "kind": kn, "day": dn, "value": id})
	return r.N != 0, err
}

// CountValues 는 그날 사이트 전체의 항목 집계에 있는 서로 다른 값의 수이다.
func (q *queries) CountValues(ctx context.Context, siteID string, kind model.Kind, day string) (int, error) {
	site, found, err := q.findSite(ctx, siteID)
	if err != nil || !found {
		return 0, err
	}
	kn, err := kindNo(kind)
	if err != nil {
		return 0, err
	}
	dn, err := dayNo(day)
	if err != nil {
		return 0, err
	}
	r, err := dbs.SelectOne[nRow](ctx, q.db, `
		SELECT count(*) AS n FROM dim_stat WHERE site_no = :site AND kind = :kind AND path_id = 0 AND day = :day`,
		dbs.P{"site": site, "kind": kn, "day": dn})
	return r.N, err
}

type pathRow struct {
	Path   string `db:"path"`
	Views  int64  `db:"views"`
	Visits int64  `db:"visits"`
}

// SelectPaths 는 [From, To) 의 경로별 합계를 읽는다. 정렬과 자르기는 호출한 쪽이 한다. (미반영분을 합친 뒤에)
func (q *queries) SelectPaths(ctx context.Context, qry model.Query) ([]model.PathRow, error) {
	site, found, err := q.findSite(ctx, qry.SiteID)
	if err != nil || !found {
		return []model.PathRow{}, err
	}
	rows, err := dbs.Select[pathRow](ctx, q.db, `
		SELECT d.path AS path, sum(g.views) AS views, sum(g.visits) AS visits FROM page_stat g
		JOIN path_dic d ON d.path_id = g.path_id
		WHERE g.site_no = :site AND g.is_event = :ev AND g.path_id <> 0 AND g.hour >= :from AND g.hour < :to
		GROUP BY g.path_id`,
		dbs.P{"site": site, "ev": b2i(qry.IsEvent), "from": qry.From.Unix(), "to": qry.To.Unix()})
	if err != nil {
		return nil, err
	}
	out := make([]model.PathRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, model.PathRow{Path: r.Path, Count: model.Count{Views: r.Views, Visits: r.Visits}})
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
	site, path, found, err := q.scope(ctx, qry.SiteID, qry.Path)
	if err != nil || !found {
		return []model.ValueRow{}, err
	}
	kind, err := kindNo(qry.Kind)
	if err != nil {
		return nil, err
	}
	from, err := dayNo(qry.FromDay)
	if err != nil {
		return nil, err
	}
	to, err := dayNo(qry.ToDay)
	if err != nil {
		return nil, err
	}
	rows, err := dbs.Select[valueRow](ctx, q.db, `
		SELECT v.value AS value, sum(g.views) AS views, sum(g.visits) AS visits FROM dim_stat g
		JOIN dim_value_dic v ON v.value_id = g.value_id
		WHERE g.site_no = :site AND g.kind = :kind AND g.path_id = :path AND g.day >= :from AND g.day <= :to
		GROUP BY g.value_id`,
		dbs.P{"site": site, "kind": kind, "path": path, "from": from, "to": to})
	if err != nil {
		return nil, err
	}
	out := make([]model.ValueRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, model.ValueRow{Value: r.Value, Count: model.Count{Views: r.Views, Visits: r.Visits}})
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
	site, path, found, err := q.scope(ctx, qry.SiteID, qry.Path)
	if err != nil || !found {
		return []model.PageRow{}, err
	}
	rows, err := dbs.Select[exportRow](ctx, q.db, `
		SELECT d.path AS path, g.is_event AS is_event, g.hour AS hour, g.views AS views, g.visits AS visits FROM page_stat g
		JOIN path_dic d ON d.path_id = g.path_id
		WHERE g.site_no = :site AND g.path_id <> 0 AND g.hour >= :from AND g.hour < :to
		  AND (:path = 0 OR (g.path_id = :path AND g.is_event = 0))`,
		dbs.P{"site": site, "path": path, "from": qry.From.Unix(), "to": qry.To.Unix()})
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
