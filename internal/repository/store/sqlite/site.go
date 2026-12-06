package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/gtcheols/rcnd-common/dbs"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

// queries 는 Reader 와 Tx 의 구현이다. 트랜잭션 안에서는 ctx 가 트랜잭션을 싣고 있다.
type queries struct{ db *dbs.DB }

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
}

const siteColumns = `site_id, site_code, name, domain, timezone, retention_days, counter_enabled,
	restrict_domain, exclude_localhost, excluded_ips, created_at`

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
	}, nil
}

func (q *queries) siteBy(ctx context.Context, where string, arg dbs.P) (model.Site, error) {
	row, err := dbs.SelectOne[siteRow](ctx, q.db, `SELECT `+siteColumns+` FROM site WHERE `+where, arg)
	if errors.Is(err, dbs.ErrNotFound) {
		return model.Site{}, model.ErrSiteNotFound
	}
	if err != nil {
		return model.Site{}, err
	}
	return row.site()
}

// Site 는 사이트 ID 로 사이트를 읽는다.
func (q *queries) Site(ctx context.Context, siteID string) (model.Site, error) {
	return q.siteBy(ctx, `site_id = :id`, dbs.P{"id": siteID})
}

// SiteByCode 는 사이트 코드로 사이트를 읽는다.
func (q *queries) SiteByCode(ctx context.Context, code string) (model.Site, error) {
	return q.siteBy(ctx, `site_code = :code`, dbs.P{"code": code})
}

// Sites 는 모든 사이트를 만든 순서로 읽는다.
func (q *queries) Sites(ctx context.Context) ([]model.Site, error) {
	rows, err := dbs.Select[siteRow](ctx, q.db, `SELECT `+siteColumns+` FROM site ORDER BY created_at, site_id`, nil)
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

// SaveSite 는 사이트를 만들거나 바꾼다.
func (q *queries) SaveSite(ctx context.Context, s model.Site) error {
	ips := s.ExcludedIPs
	if ips == nil {
		ips = []string{}
	}
	b, err := json.Marshal(ips)
	if err != nil {
		return err
	}
	_, err = dbs.Exec(ctx, q.db, `
		INSERT INTO site (`+siteColumns+`)
		VALUES (:site_id, :site_code, :name, :domain, :timezone, :retention_days, :counter_enabled,
		        :restrict_domain, :exclude_localhost, :excluded_ips, :created_at)
		ON CONFLICT(site_id) DO UPDATE SET
		    site_code = excluded.site_code, name = excluded.name, domain = excluded.domain,
		    timezone = excluded.timezone, retention_days = excluded.retention_days,
		    counter_enabled = excluded.counter_enabled, restrict_domain = excluded.restrict_domain,
		    exclude_localhost = excluded.exclude_localhost, excluded_ips = excluded.excluded_ips`,
		siteRow{
			SiteID: s.SiteID, SiteCode: s.SiteCode, Name: s.Name, Domain: s.Domain, Timezone: s.Timezone,
			RetentionDays: s.RetentionDays, CounterEnabled: b2i(s.CounterEnabled), RestrictDomain: b2i(s.RestrictDomain),
			ExcludeLocalhost: b2i(s.ExcludeLocalhost), ExcludedIPs: string(b), CreatedAt: s.CreatedAt.Unix(),
		})
	return err
}
