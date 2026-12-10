package sqlite

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/rcnd-labs/rcnd-common/dbs"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

type countOf struct {
	N int `db:"n"`
}

func rowsOf(t *testing.T, s *Store, table string) int {
	t.Helper()
	r, err := dbs.SelectOne[countOf](context.Background(), s.db, `SELECT count(*) AS n FROM `+table, nil)
	if err != nil {
		t.Fatal(err)
	}
	return r.N
}

func oneDelta(site, path, value string) model.Delta {
	h := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC).Unix()
	one := model.Count{Views: 1, Visits: 1}
	return model.Delta{
		Pages:  map[model.PageKey]model.Count{{SiteID: site, Path: path, Hour: h}: one, {SiteID: site, Hour: h}: one},
		Totals: map[model.TotalKey]model.Count{{SiteID: site, Path: path}: one},
		Dims: map[model.DimKey]model.Count{
			{SiteID: site, Kind: model.KindBrowser, Day: "2026-12-06", Value: value}:             one,
			{SiteID: site, Kind: model.KindBrowser, Path: path, Day: "2026-12-06", Value: value}: one,
		},
	}
}

// 롤백한 트랜잭션이 만든 번호가 다음 트랜잭션의 캐시에 남지 않아야 한다.
func TestDictionaryDoesNotKeepRolledBackIDs(t *testing.T) {
	ctx := context.Background()
	s, _ := open(t)
	inTx(t, s, func(ctx context.Context, tx store.Tx) error { return tx.UpsertSite(ctx, testSite()) })

	boom := errors.New("boom")
	if _, err := s.RunTx(ctx, func(ctx context.Context, tx store.Tx) error {
		if err := tx.ApplyDelta(ctx, oneDelta("s1", "/rolled-back", "Firefox")); err != nil {
			return err
		}
		return boom
	}); !errors.Is(err, boom) {
		t.Fatal(err)
	}
	if n := rowsOf(t, s, "path_dic") + rowsOf(t, s, "dim_value_dic"); n != 0 {
		t.Fatalf("롤백했는데 사전 행이 남았다: %d", n)
	}

	inTx(t, s, func(ctx context.Context, tx store.Tx) error {
		return tx.ApplyDelta(ctx, oneDelta("s1", "/kept", "Chrome"))
	})
	paths, err := s.Reader().SelectPaths(ctx, model.Query{SiteID: "s1", From: time.Unix(0, 0), To: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil || len(paths) != 1 || paths[0].Path != "/kept" {
		t.Fatalf("경로 순위 = %+v, %v", paths, err)
	}
	values, err := s.Reader().SelectDimension(ctx, model.DimQuery{SiteID: "s1", Path: "/kept", Kind: model.KindBrowser, FromDay: "2026-12-06", ToDay: "2026-12-06"})
	if err != nil || len(values) != 1 || values[0].Value != "Chrome" {
		t.Fatalf("항목 순위 = %+v, %v", values, err)
	}
}

func TestValueCounts(t *testing.T) {
	ctx := context.Background()
	s, _ := open(t)
	inTx(t, s, func(ctx context.Context, tx store.Tx) error {
		if err := tx.UpsertSite(ctx, testSite()); err != nil {
			return err
		}
		if err := tx.ApplyDelta(ctx, oneDelta("s1", "/a", "Chrome")); err != nil {
			return err
		}
		return tx.ApplyDelta(ctx, oneDelta("s1", "/a", "Safari"))
	})
	r := s.Reader()
	// 사이트 전체의 행만 센다. (페이지별 행은 같은 값을 따른다)
	if n, err := r.CountValues(ctx, "s1", model.KindBrowser, "2026-12-06"); err != nil || n != 2 {
		t.Fatalf("CountValues = %d, %v", n, err)
	}
	if n, _ := r.CountValues(ctx, "s1", model.KindBrowser, "2026-12-07"); n != 0 {
		t.Fatalf("다른 날짜 = %d", n)
	}
	if ok, err := r.ExistsValue(ctx, "s1", model.KindBrowser, "2026-12-06", "Safari"); err != nil || !ok {
		t.Fatalf("ExistsValue(Safari) = %v, %v", ok, err)
	}
	if ok, _ := r.ExistsValue(ctx, "s1", model.KindOS, "2026-12-06", "Safari"); ok {
		t.Fatal("다른 종류에서 찾았다")
	}
	if ok, _ := r.ExistsValue(ctx, "s1", model.KindBrowser, "2026-12-06", "Edge"); ok {
		t.Fatal("없는 값을 찾았다")
	}
}

func TestUnknownSiteAndPathReadEmpty(t *testing.T) {
	ctx := context.Background()
	s, _ := open(t)
	inTx(t, s, func(ctx context.Context, tx store.Tx) error { return tx.UpsertSite(ctx, testSite()) })
	r := s.Reader()
	q := model.Query{SiteID: "none", From: time.Unix(0, 0), To: time.Now()}
	if rows, err := r.SelectSeries(ctx, q); err != nil || len(rows) != 0 {
		t.Fatalf("없는 사이트 = %v, %v", rows, err)
	}
	q.SiteID, q.Path = "s1", "/none"
	if rows, err := r.SelectSeries(ctx, q); err != nil || len(rows) != 0 {
		t.Fatalf("없는 경로 = %v, %v", rows, err)
	}
	_, err := s.RunTx(ctx, func(ctx context.Context, tx store.Tx) error { return tx.ApplyDelta(ctx, oneDelta("none", "/a", "x")) })
	if !errors.Is(err, model.ErrSiteNotFound) {
		t.Fatalf("없는 사이트의 집계 = %v, want SITE_NOT_FOUND", err)
	}
}

// 사이트를 지우면 그 사이트의 경로 사전도 지우고, 다른 사이트의 것은 남긴다.
func TestDeleteSiteRemovesPathDictionary(t *testing.T) {
	ctx := context.Background()
	s, _ := open(t)
	other := testSite()
	other.SiteID, other.SiteCode = "s2", "def456"
	inTx(t, s, func(ctx context.Context, tx store.Tx) error {
		for _, site := range []model.Site{testSite(), other} {
			if err := tx.UpsertSite(ctx, site); err != nil {
				return err
			}
			if err := tx.ApplyDelta(ctx, oneDelta(site.SiteID, "/a", "Chrome")); err != nil {
				return err
			}
		}
		return nil
	})
	if n := rowsOf(t, s, "path_dic"); n != 2 {
		t.Fatalf("사전 행 = %d, want 2", n)
	}
	inTx(t, s, func(ctx context.Context, tx store.Tx) error { return tx.DeleteSite(ctx, "s1") })
	if n := rowsOf(t, s, "path_dic"); n != 1 {
		t.Fatalf("지운 뒤 사전 행 = %d, want 1", n)
	}
	if rows, _ := s.Reader().SelectPaths(ctx, model.Query{SiteID: "s2", From: time.Unix(0, 0), To: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}); len(rows) != 1 {
		t.Fatalf("다른 사이트의 순위 = %+v", rows)
	}
}

// 문자열 키를 쓰던 DB(스키마 3)의 집계가 번호 키 구조로 옮겨지고 읽힌다.
func TestMigrationConvertsStringKeys(t *testing.T) {
	ctx := context.Background()
	path := t.TempDir() + "/old.db"
	db, err := dbs.Open(dbs.Config{Type: "sqlite", DSN: dsn(path), MaxOpenConns: 1}, dbs.WithLogParams(false))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	all, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	if err := applyMigrations(ctx, db, all[:3]); err != nil {
		t.Fatal(err)
	}
	h := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC).Unix()
	for _, stmt := range []string{
		`INSERT INTO site VALUES ('s1','abc123','블로그','blog.example.com','Asia/Seoul',730,1,0,0,'[]',1)`,
		`INSERT INTO site VALUES ('s2','def456','두번째','b.example.com','UTC',730,0,0,0,'[]',2)`,
		`INSERT INTO page_stat VALUES ('s1','',0,` + itoa(h) + `,5,3), ('s1','/a',0,` + itoa(h) + `,4,2), ('s1','click',1,` + itoa(h) + `,1,1), ('s2','/a',0,` + itoa(h) + `,9,9)`,
		`INSERT INTO total_counter VALUES ('s1','',5,3), ('s1','/a',4,2)`,
		`INSERT INTO dim_stat VALUES ('s1','browser','','2026-12-06','Chrome',5,3), ('s1','browser','/a','2026-12-06','Chrome',4,2), ('s1','referrer','','2026-12-06','',5,3)`,
	} {
		if _, err := dbs.Exec(ctx, db, stmt, nil); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if err := applyMigrations(ctx, db, all); err != nil {
		t.Fatal(err)
	}

	r := &queries{db: db}
	from, to := time.Unix(h-3600, 0), time.Unix(h+3600, 0)
	if rows, err := r.SelectSeries(ctx, model.Query{SiteID: "s1", Path: "/a", From: from, To: to}); err != nil || len(rows) != 1 || rows[0].Views != 4 {
		t.Fatalf("경로의 시간 집계 = %+v, %v", rows, err)
	}
	if rows, err := r.SelectSeries(ctx, model.Query{SiteID: "s1", From: from, To: to}); err != nil || len(rows) != 1 || rows[0].Views != 5 {
		t.Fatalf("사이트 전체의 시간 집계 = %+v, %v", rows, err)
	}
	if rows, err := r.SelectSeries(ctx, model.Query{SiteID: "s1", Path: "click", IsEvent: true, From: from, To: to}); err != nil || len(rows) != 1 {
		t.Fatalf("이벤트 = %+v, %v", rows, err)
	}
	if rows, err := r.SelectSeries(ctx, model.Query{SiteID: "s2", Path: "/a", From: from, To: to}); err != nil || len(rows) != 1 || rows[0].Views != 9 {
		t.Fatalf("다른 사이트의 같은 경로 = %+v, %v", rows, err)
	}
	if total, err := r.GetTotal(ctx, "s1", "/a"); err != nil || total.Views != 4 {
		t.Fatalf("누적 = %+v, %v", total, err)
	}
	for path, want := range map[string]int64{"": 5, "/a": 4} {
		rows, err := r.SelectDimension(ctx, model.DimQuery{SiteID: "s1", Path: path, Kind: model.KindBrowser, FromDay: "2026-12-06", ToDay: "2026-12-06"})
		if err != nil || len(rows) != 1 || rows[0].Value != "Chrome" || rows[0].Views != want {
			t.Fatalf("항목 순위(%q) = %+v, %v", path, rows, err)
		}
	}
	if rows, err := r.SelectDimension(ctx, model.DimQuery{SiteID: "s1", Kind: model.KindReferrer, FromDay: "2026-12-06", ToDay: "2026-12-06"}); err != nil || len(rows) != 1 || rows[0].Value != "" {
		t.Fatalf("직접 방문 = %+v, %v", rows, err)
	}
	// 열어 보기용 보기는 문자열로 풀어 준다.
	v, err := dbs.SelectOne[countOf](ctx, db, `SELECT count(*) AS n FROM dim_stat_v WHERE site_id = 's1' AND kind = 'browser' AND path = '/a' AND day = '2026-12-06' AND value = 'Chrome'`, nil)
	if err != nil || v.N != 1 {
		t.Fatalf("dim_stat_v = %+v, %v", v, err)
	}
	// 같은 번호의 사이트가 새로 생기지 않는다.
	s := &Store{db: db, q: r}
	third := testSite()
	third.SiteID, third.SiteCode = "s3", "ghi789"
	inTx(t, s, func(ctx context.Context, tx store.Tx) error { return tx.UpsertSite(ctx, third) })
	if n, _, _ := r.findSite(ctx, "s3"); n != 3 {
		t.Fatalf("새 사이트 번호 = %d, want 3", n)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
