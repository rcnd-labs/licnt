package sqlite

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/rcnd-labs/rcnd-common/dbs"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

type archivePageRow struct {
	PathID  int64 `db:"path_id"`
	IsEvent int64 `db:"is_event"`
	Hour    int64 `db:"hour"`
	Views   int64 `db:"views"`
	Visits  int64 `db:"visits"`
}

type archiveDimRow struct {
	Kind    int64 `db:"kind"`
	PathID  int64 `db:"path_id"`
	Day     int64 `db:"day"`
	ValueID int64 `db:"value_id"`
	Views   int64 `db:"views"`
	Visits  int64 `db:"visits"`
}

type archivePathRow struct {
	PathID int64  `db:"path_id"`
	Path   string `db:"path"`
}

type archiveValueRow struct {
	ValueID int64  `db:"value_id"`
	Value   string `db:"value"`
}

// siteArchive 는 한 사이트의 그 달 행이다.
type siteArchive struct {
	siteNo int64
	pages  []archivePageRow
	dims   []archiveDimRow
	paths  []archivePathRow
	values []archiveValueRow
}

func (a siteArchive) rows() int { return len(a.pages) + len(a.dims) }

// ExportMonth 는 month(YYYY-MM)의 상세 집계를 새 DB 파일 path 에 담고 담은 행 수를 돌려준다.
// 달은 사이트 시간대의 날짜로 나눈다. 파일은 서비스 DB 와 같은 스키마이며 사이트의 이름·도메인·시간대와
// 그 달의 시간 집계, 항목 집계(와 경로·값 사전)만 담는다. 누적 카운터, API 토큰, 방문자 해시, 솔트,
// 제외 IP 는 담지 않는다. 담을 행이 없으면 파일을 만들지 않고 0 을 돌려준다. 서비스 DB 는 바꾸지 않는다.
func (q *queries) ExportMonth(ctx context.Context, month, path string) (int, error) {
	first, err := time.Parse("2006-01", month)
	if err != nil {
		return 0, fmt.Errorf("sqlite: bad month %q: %w", month, err)
	}
	sites, err := q.SelectSites(ctx)
	if err != nil {
		return 0, err
	}
	// 읽기를 모두 마친 뒤에 쓴다. (다른 DB 의 트랜잭션 ctx 와 섞이지 않게 함)
	data := map[string]siteArchive{}
	kept := sites[:0:0]
	total := 0
	for _, s := range sites {
		no, found, err := q.findSite(ctx, s.SiteID)
		if err != nil {
			return 0, err
		}
		if !found {
			continue
		}
		loc, lerr := time.LoadLocation(s.Timezone)
		if lerr != nil {
			loc = time.UTC
		}
		start := time.Date(first.Year(), first.Month(), 1, 0, 0, 0, 0, loc)
		end := start.AddDate(0, 1, 0)
		dfrom, err := dayNo(start.Format(time.DateOnly))
		if err != nil {
			return 0, err
		}
		dto, err := dayNo(end.Format(time.DateOnly))
		if err != nil {
			return 0, err
		}
		p := dbs.P{"site": no, "hfrom": start.Unix(), "hto": end.Unix(), "dfrom": dfrom, "dto": dto}
		a := siteArchive{siteNo: no}
		if a.pages, err = dbs.Select[archivePageRow](ctx, q.db,
			`SELECT path_id, is_event, hour, views, visits FROM page_stat WHERE site_no = :site AND hour >= :hfrom AND hour < :hto`, p); err != nil {
			return 0, err
		}
		if a.dims, err = dbs.Select[archiveDimRow](ctx, q.db,
			`SELECT kind, path_id, day, value_id, views, visits FROM dim_stat WHERE site_no = :site AND day >= :dfrom AND day < :dto`, p); err != nil {
			return 0, err
		}
		if a.rows() == 0 {
			continue
		}
		if a.paths, err = dbs.Select[archivePathRow](ctx, q.db,
			`SELECT path_id, path FROM path_dic WHERE site_no = :site AND path_id IN (
			    SELECT path_id FROM page_stat WHERE site_no = :site AND hour >= :hfrom AND hour < :hto
			    UNION SELECT path_id FROM dim_stat WHERE site_no = :site AND day >= :dfrom AND day < :dto)`, p); err != nil {
			return 0, err
		}
		if a.values, err = dbs.Select[archiveValueRow](ctx, q.db,
			`SELECT value_id, value FROM dim_value_dic WHERE value_id IN (
			    SELECT value_id FROM dim_stat WHERE site_no = :site AND day >= :dfrom AND day < :dto)`, p); err != nil {
			return 0, err
		}
		data[s.SiteID] = a
		kept = append(kept, s)
		total += a.rows()
	}
	if total == 0 {
		return 0, nil
	}
	if err := writeArchive(ctx, path, kept, data); err != nil {
		removeDB(path)
		return 0, err
	}
	return total, nil
}

// writeArchive 는 새 DB 파일을 만들고 행을 넣는다. 번호(site_no, path_id, value_id)는 서비스 DB 와 같게 둔다.
func writeArchive(ctx context.Context, path string, sites []model.Site, data map[string]siteArchive) error {
	removeDB(path)
	dst, err := Open(ctx, path)
	if err != nil {
		return err
	}
	err = dbs.RunTx(ctx, dst.db, func(ctx context.Context) error {
		for _, s := range sites {
			a := data[s.SiteID]
			if _, err := dbs.Exec(ctx, dst.db, `
				INSERT INTO site (site_id, site_code, name, domain, timezone, retention_days, counter_enabled,
				                  restrict_domain, exclude_localhost, excluded_ips, created_at, site_no)
				VALUES (:id, :code, :name, :domain, :tz, :ret, 0, 0, 0, '[]', :at, :no)`,
				dbs.P{"id": s.SiteID, "code": s.SiteCode, "name": s.Name, "domain": s.Domain, "tz": s.Timezone,
					"ret": s.RetentionDays, "at": s.CreatedAt.Unix(), "no": a.siteNo}); err != nil {
				return err
			}
			for _, r := range a.paths {
				if _, err := dbs.Exec(ctx, dst.db, `INSERT INTO path_dic (path_id, site_no, path) VALUES (:id, :no, :path)`,
					dbs.P{"id": r.PathID, "no": a.siteNo, "path": r.Path}); err != nil {
					return err
				}
			}
			for _, r := range a.values {
				if _, err := dbs.Exec(ctx, dst.db, `INSERT OR IGNORE INTO dim_value_dic (value_id, value) VALUES (:id, :value)`,
					dbs.P{"id": r.ValueID, "value": r.Value}); err != nil {
					return err
				}
			}
			for _, r := range a.pages {
				if _, err := dbs.Exec(ctx, dst.db, `
					INSERT INTO page_stat (site_no, path_id, is_event, hour, views, visits) VALUES (:no, :path, :ev, :hour, :views, :visits)`,
					dbs.P{"no": a.siteNo, "path": r.PathID, "ev": r.IsEvent, "hour": r.Hour, "views": r.Views, "visits": r.Visits}); err != nil {
					return err
				}
			}
			for _, r := range a.dims {
				if _, err := dbs.Exec(ctx, dst.db, `
					INSERT INTO dim_stat (site_no, kind, path_id, day, value_id, views, visits) VALUES (:no, :kind, :path, :day, :value, :views, :visits)`,
					dbs.P{"no": a.siteNo, "kind": r.Kind, "path": r.PathID, "day": r.Day, "value": r.ValueID, "views": r.Views, "visits": r.Visits}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err == nil {
		// 파일 하나로 올릴 수 있게 로그 파일(WAL)을 본 파일에 합친다.
		_, err = dbs.Exec(ctx, dst.db, `PRAGMA wal_checkpoint(TRUNCATE)`, nil)
	}
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	return err
}

// removeDB 는 DB 파일과 딸린 로그 파일을 지운다. 없어도 오류가 아니다.
func removeDB(path string) {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		_ = os.Remove(path + suffix)
	}
}

type monthRow struct {
	Month string `db:"month"`
}

// SelectArchives 는 보관을 마친 달(YYYY-MM)을 이른 달부터 읽는다.
func (q *queries) SelectArchives(ctx context.Context) ([]string, error) {
	rows, err := dbs.Select[monthRow](ctx, q.db, `SELECT month FROM archive ORDER BY month`, nil)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Month
	}
	return out, nil
}

// InsertArchive 는 보관을 마친 달을 기록한다. 이미 있으면 바꾸지 않는다.
func (q *queries) InsertArchive(ctx context.Context, month string, at time.Time) error {
	_, err := dbs.Exec(ctx, q.db, `INSERT OR IGNORE INTO archive (month, archived_at) VALUES (:month, :at)`,
		dbs.P{"month": month, "at": at.Unix()})
	return err
}
