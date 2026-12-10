package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/rcnd-labs/rcnd-common/dbs"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

// queries 는 Reader 와 Tx 의 구현이다. 트랜잭션 안에서는 ctx 가 트랜잭션을 싣고 있다.
type queries struct {
	db  *dbs.DB
	dic *dicCache // 쓰기 트랜잭션에서만 있다
}

type siteRow struct {
	SiteID           string `db:"site_id"`
	SiteCode         string `db:"site_code"`
	Name             string `db:"name"`
	Domain           string `db:"domain"`
	Timezone         string `db:"timezone"`
	RetentionDays    int    `db:"retention_days"`
	CounterEnabled   int    `db:"counter_enabled"`
	RestrictDomain   int    `db:"restrict_domain"`
	ExcludeLocalhost int    `db:"exclude_localhost"`
	ExcludedIPs      string `db:"excluded_ips"`
	CreatedAt        int64  `db:"created_at"`
	CleanedDay       string `db:"cleaned_day"`
	DetailFrom       string `db:"detail_from"`
}

const siteColumns = `site_id, site_code, name, domain, timezone, retention_days, counter_enabled,
	restrict_domain, exclude_localhost, excluded_ips, created_at`

// 컴파일할 때 이어 붙는 상수이다. 실행 중에 문자열을 더하지 않는다.
const (
	selectSite = `SELECT ` + siteColumns + `, cleaned_day, detail_from FROM site`
	upsertSite = `INSERT INTO site (` + siteColumns + `, site_no)
		VALUES (:site_id, :site_code, :name, :domain, :timezone, :retention_days, :counter_enabled,
		        :restrict_domain, :exclude_localhost, :excluded_ips, :created_at, (SELECT coalesce(max(site_no), 0) + 1 FROM site))
		ON CONFLICT(site_id) DO UPDATE SET
		    site_code = excluded.site_code, name = excluded.name, domain = excluded.domain,
		    timezone = excluded.timezone, retention_days = excluded.retention_days,
		    counter_enabled = excluded.counter_enabled, restrict_domain = excluded.restrict_domain,
		    exclude_localhost = excluded.exclude_localhost, excluded_ips = excluded.excluded_ips`
)

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (r siteRow) site() (model.Site, error) {
	var ips []string
	if err := json.Unmarshal([]byte(r.ExcludedIPs), &ips); err != nil {
		return model.Site{}, err
	}
	return model.Site{
		SiteID: r.SiteID, SiteCode: r.SiteCode, Name: r.Name, Domain: r.Domain, Timezone: r.Timezone,
		RetentionDays: r.RetentionDays, CounterEnabled: r.CounterEnabled != 0, RestrictDomain: r.RestrictDomain != 0,
		ExcludeLocalhost: r.ExcludeLocalhost != 0, ExcludedIPs: ips, CreatedAt: time.Unix(r.CreatedAt, 0).UTC(),
		CleanedDay: r.CleanedDay, DetailFrom: r.DetailFrom,
	}, nil
}

// siteBy 는 조건(상수 문자열)에 맞는 사이트 하나를 읽는다. 값은 arg 로만 넘긴다.
func (q *queries) siteBy(ctx context.Context, cond string, arg dbs.P) (model.Site, error) {
	sqlText, params, err := dbs.NewSQLBuilder(selectSite).Where(cond, arg).Build()
	if err != nil {
		return model.Site{}, err
	}
	row, err := dbs.SelectOne[siteRow](ctx, q.db, sqlText, params)
	if errors.Is(err, dbs.ErrNotFound) {
		return model.Site{}, model.ErrSiteNotFound
	}
	if err != nil {
		return model.Site{}, err
	}
	return row.site()
}

// GetSite 는 사이트 ID 로 사이트를 읽는다.
func (q *queries) GetSite(ctx context.Context, siteID string) (model.Site, error) {
	return q.siteBy(ctx, `site_id = :id`, dbs.P{"id": siteID})
}

// GetSiteByCode 는 사이트 코드로 사이트를 읽는다.
func (q *queries) GetSiteByCode(ctx context.Context, code string) (model.Site, error) {
	return q.siteBy(ctx, `site_code = :code`, dbs.P{"code": code})
}

// SelectSites 는 모든 사이트를 만든 순서로 읽는다.
func (q *queries) SelectSites(ctx context.Context) ([]model.Site, error) {
	sqlText, params, err := dbs.NewSQLBuilder(selectSite).OrderBy("created_at, site_id").Build()
	if err != nil {
		return nil, err
	}
	rows, err := dbs.Select[siteRow](ctx, q.db, sqlText, params)
	if err != nil {
		return nil, err
	}
	out := make([]model.Site, 0, len(rows))
	for _, r := range rows {
		s, err := r.site()
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

// UpsertSite 는 사이트를 만들거나 바꾼다.
func (q *queries) UpsertSite(ctx context.Context, s model.Site) error {
	ips := s.ExcludedIPs
	if ips == nil {
		ips = []string{}
	}
	b, err := json.Marshal(ips)
	if err != nil {
		return err
	}
	_, err = dbs.Exec(ctx, q.db, upsertSite,
		siteRow{
			SiteID: s.SiteID, SiteCode: s.SiteCode, Name: s.Name, Domain: s.Domain, Timezone: s.Timezone,
			RetentionDays: s.RetentionDays, CounterEnabled: b2i(s.CounterEnabled), RestrictDomain: b2i(s.RestrictDomain),
			ExcludeLocalhost: b2i(s.ExcludeLocalhost), ExcludedIPs: string(b), CreatedAt: s.CreatedAt.Unix(),
		})
	return err
}

// UpdateCleanup 은 사이트의 정리 진행을 기록한다.
func (q *queries) UpdateCleanup(ctx context.Context, siteID, cleanedDay, detailFrom string) error {
	_, err := dbs.Exec(ctx, q.db, `UPDATE site SET cleaned_day = :cleaned, detail_from = :detail WHERE site_id = :site`,
		dbs.P{"site": siteID, "cleaned": cleanedDay, "detail": detailFrom})
	return err
}

// 사이트에 딸린 데이터를 지우는 문장이다. 사이트 행은 마지막에 지운다.
var deleteSite = []string{
	`DELETE FROM page_stat WHERE site_no = (SELECT site_no FROM site WHERE site_id = :site)`,
	`DELETE FROM dim_stat WHERE site_no = (SELECT site_no FROM site WHERE site_id = :site)`,
	`DELETE FROM total_counter WHERE site_no = (SELECT site_no FROM site WHERE site_id = :site)`,
	`DELETE FROM path_dic WHERE site_no = (SELECT site_no FROM site WHERE site_id = :site)`,
	`DELETE FROM visitor WHERE site_id = :site`,
	`DELETE FROM api_token WHERE site_id = :site`,
	`DELETE FROM site WHERE site_id = :site`,
}

// DeleteSite 는 사이트와 그 데이터를 지운다. 트랜잭션 안에서 부른다.
func (q *queries) DeleteSite(ctx context.Context, siteID string) error {
	for _, stmt := range deleteSite {
		if _, err := dbs.Exec(ctx, q.db, stmt, dbs.P{"site": siteID}); err != nil {
			return err
		}
	}
	return nil
}
