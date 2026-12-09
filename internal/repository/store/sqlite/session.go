package sqlite

import (
	"context"
	"time"

	"github.com/rcnd-labs/rcnd-common/dbs"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

type saltRow struct {
	CreatedAt int64  `db:"created_at"`
	Salt      []byte `db:"salt"`
}

// SelectSalts 는 보관 중인 솔트를 새 것부터 읽는다.
func (q *queries) SelectSalts(ctx context.Context) ([]model.Salt, error) {
	rows, err := dbs.Select[saltRow](ctx, q.db, `SELECT created_at, salt FROM salt ORDER BY created_at DESC LIMIT 2`, nil)
	if err != nil {
		return nil, err
	}
	out := make([]model.Salt, 0, len(rows))
	for _, r := range rows {
		out = append(out, model.Salt{Value: r.Salt, CreatedAt: time.Unix(r.CreatedAt, 0).UTC()})
	}
	return out, nil
}

// InsertSalt 는 새 솔트를 넣고 직전 값보다 오래된 것을 지운다.
func (q *queries) InsertSalt(ctx context.Context, s model.Salt) error {
	if _, err := dbs.Exec(ctx, q.db, `INSERT OR REPLACE INTO salt (created_at, salt) VALUES (:at, :salt)`,
		dbs.P{"at": s.CreatedAt.Unix(), "salt": s.Value}); err != nil {
		return err
	}
	_, err := dbs.Exec(ctx, q.db,
		`DELETE FROM salt WHERE created_at NOT IN (SELECT created_at FROM salt ORDER BY created_at DESC LIMIT 2)`, nil)
	return err
}

// ExistsVisit 은 hashes 중 하나의 방문이 at 에 아직 유효한지 알려 준다.
func (q *queries) ExistsVisit(ctx context.Context, siteID, path string, event bool, hashes [][]byte, at time.Time) (bool, error) {
	for _, h := range hashes {
		r, err := dbs.SelectOne[nRow](ctx, q.db, `
			SELECT EXISTS(SELECT 1 FROM visitor WHERE site_id = :site AND path = :path AND is_event = :ev
			    AND visitor_hash = :hash AND expires_at > :at) AS n`,
			dbs.P{"site": siteID, "path": path, "ev": b2i(event), "hash": h, "at": at.Unix()})
		if err != nil || r.N != 0 {
			return r.N != 0, err
		}
	}
	return false, nil
}

// UpsertVisit 은 방문자 해시를 저장한다.
func (q *queries) UpsertVisit(ctx context.Context, v model.Visit) error {
	_, err := dbs.Exec(ctx, q.db, `
		INSERT INTO visitor (site_id, path, is_event, visitor_hash, expires_at) VALUES (:site, :path, :ev, :hash, :expires)
		ON CONFLICT(site_id, path, is_event, visitor_hash) DO UPDATE SET expires_at = excluded.expires_at`,
		dbs.P{"site": v.SiteID, "path": v.Path, "ev": b2i(v.IsEvent), "hash": v.Hash, "expires": v.ExpiresAt.Unix()})
	return err
}

// DeleteExpiredVisits 는 만료된 방문자 해시를 limit 개까지 지운다.
func (q *queries) DeleteExpiredVisits(ctx context.Context, now time.Time, limit int) error {
	_, err := dbs.Exec(ctx, q.db, `
		DELETE FROM visitor WHERE (site_id, path, is_event, visitor_hash) IN (
		    SELECT site_id, path, is_event, visitor_hash FROM visitor WHERE expires_at <= :now LIMIT :limit)`,
		dbs.P{"now": now.Unix(), "limit": limit})
	return err
}
