package sqlite

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rcnd-labs/rcnd-common/dbs"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

// 집계는 사이트, 경로, 항목 값을 번호로 저장한다. (행마다 긴 문자열을 되풀이하지 않기 위함)
// 번호는 이 패키지 안에서만 쓰고, store 의 메서드는 문자열을 주고받는다.

// siteWide 는 사이트 전체 행의 path_id 이다. path_dic 에 행을 두지 않는다.
const siteWide = 0

// kindNos 는 항목 종류의 번호이다. 저장된 값이므로 바꾸지 않는다.
var kindNos = map[model.Kind]int{
	model.KindReferrer: 1, model.KindCampaign: 2, model.KindBrowser: 3,
	model.KindOS: 4, model.KindSize: 5, model.KindLanguage: 6,
}

func kindNo(k model.Kind) (int, error) {
	n, ok := kindNos[k]
	if !ok {
		return 0, fmt.Errorf("sqlite: unknown dimension kind %q", k)
	}
	return n, nil
}

// dayNo 는 YYYY-MM-DD 를 1970-01-01 부터의 일 수로 바꾼다.
func dayNo(day string) (int64, error) {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return 0, fmt.Errorf("sqlite: bad day %q: %w", day, err)
	}
	return t.Unix() / 86400, nil
}

type pathRef struct {
	site int64
	path string
}

// dicCache 는 쓰기 트랜잭션 하나 안에서 찾은 번호를 기억한다. 롤백된 번호가 남지 않도록 트랜잭션이 끝나면 버린다.
type dicCache struct {
	sites  map[string]int64
	paths  map[pathRef]int64
	values map[string]int64
}

func newDicCache() *dicCache {
	return &dicCache{sites: map[string]int64{}, paths: map[pathRef]int64{}, values: map[string]int64{}}
}

type idRow struct {
	ID int64 `db:"id"`
}

// findSite 는 사이트의 내부 번호를 읽는다. 없는 사이트는 found 가 거짓이다.
func (q *queries) findSite(ctx context.Context, siteID string) (n int64, found bool, err error) {
	if q.dic != nil {
		if n, ok := q.dic.sites[siteID]; ok {
			return n, true, nil
		}
	}
	r, err := dbs.SelectOne[idRow](ctx, q.db, `SELECT site_no AS id FROM site WHERE site_id = :site`, dbs.P{"site": siteID})
	if errors.Is(err, dbs.ErrNotFound) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if q.dic != nil {
		q.dic.sites[siteID] = r.ID
	}
	return r.ID, true, nil
}

// mustSite 는 쓰기에서 쓴다. 없는 사이트의 집계는 쓸 수 없다.
func (q *queries) mustSite(ctx context.Context, siteID string) (int64, error) {
	n, found, err := q.findSite(ctx, siteID)
	if err == nil && !found {
		return 0, model.ErrSiteNotFound
	}
	return n, err
}

// findPath 는 경로의 번호를 읽는다. 빈 경로(사이트 전체)는 항상 있다.
func (q *queries) findPath(ctx context.Context, site int64, path string) (id int64, found bool, err error) {
	if path == "" {
		return siteWide, true, nil
	}
	ref := pathRef{site, path}
	if q.dic != nil {
		if id, ok := q.dic.paths[ref]; ok {
			return id, true, nil
		}
	}
	r, err := dbs.SelectOne[idRow](ctx, q.db, `SELECT path_id AS id FROM path_dic WHERE site_no = :site AND path = :path`,
		dbs.P{"site": site, "path": path})
	if errors.Is(err, dbs.ErrNotFound) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if q.dic != nil {
		q.dic.paths[ref] = r.ID
	}
	return r.ID, true, nil
}

// pathID 는 경로의 번호를 읽고, 없으면 만든다. 쓰기 트랜잭션 안에서 쓴다.
func (q *queries) pathID(ctx context.Context, site int64, path string) (int64, error) {
	if id, found, err := q.findPath(ctx, site, path); err != nil || found {
		return id, err
	}
	if _, err := dbs.Exec(ctx, q.db, `INSERT INTO path_dic (site_no, path) VALUES (:site, :path) ON CONFLICT DO NOTHING`,
		dbs.P{"site": site, "path": path}); err != nil {
		return 0, err
	}
	id, _, err := q.findPath(ctx, site, path)
	return id, err
}

// findValue 는 항목 값의 번호를 읽는다. 없으면 found 가 거짓이다.
func (q *queries) findValue(ctx context.Context, value string) (id int64, found bool, err error) {
	if q.dic != nil {
		if id, ok := q.dic.values[value]; ok {
			return id, true, nil
		}
	}
	r, err := dbs.SelectOne[idRow](ctx, q.db, `SELECT value_id AS id FROM dim_value_dic WHERE value = :value`, dbs.P{"value": value})
	if errors.Is(err, dbs.ErrNotFound) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if q.dic != nil {
		q.dic.values[value] = r.ID
	}
	return r.ID, true, nil
}

// valueID 는 항목 값의 번호를 읽고, 없으면 만든다. 쓰기 트랜잭션 안에서 쓴다.
func (q *queries) valueID(ctx context.Context, value string) (int64, error) {
	if id, found, err := q.findValue(ctx, value); err != nil || found {
		return id, err
	}
	if _, err := dbs.Exec(ctx, q.db, `INSERT INTO dim_value_dic (value) VALUES (:value) ON CONFLICT DO NOTHING`, dbs.P{"value": value}); err != nil {
		return 0, err
	}
	id, _, err := q.findValue(ctx, value)
	return id, err
}
