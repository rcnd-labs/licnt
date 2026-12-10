package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/rcnd-labs/rcnd-common/dbs"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

func open(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "licnt.db")
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, path
}

func testSite() model.Site {
	return model.Site{
		SiteID: "s1", SiteCode: "abc123", Name: "블로그", Domain: "blog.example.com", Timezone: "Asia/Seoul",
		RetentionDays: 730, CounterEnabled: true, ExcludedIPs: []string{"10.0.0.0/8"},
		CreatedAt: time.Date(2026, 12, 6, 1, 2, 3, 0, time.UTC),
	}
}

func inTx(t *testing.T, s *Store, fn func(ctx context.Context, tx store.Tx) error) bool {
	t.Helper()
	changed, err := s.RunTx(context.Background(), fn)
	if err != nil {
		t.Fatal(err)
	}
	return changed
}

func TestSiteRoundTrip(t *testing.T) {
	ctx := context.Background()
	s, _ := open(t)
	want := testSite()
	if !inTx(t, s, func(ctx context.Context, tx store.Tx) error { return tx.UpsertSite(ctx, want) }) {
		t.Fatal("사이트를 저장했는데 changed 가 거짓이다")
	}
	for name, get := range map[string]func() (model.Site, error){
		"ID": func() (model.Site, error) { return s.Reader().GetSite(ctx, "s1") },
		"코드": func() (model.Site, error) { return s.Reader().GetSiteByCode(ctx, "abc123") },
	} {
		got, err := get()
		if err != nil {
			t.Fatalf("%s 로 읽기: %v", name, err)
		}
		if got.Name != want.Name || got.Timezone != want.Timezone || !got.CounterEnabled || got.RestrictDomain ||
			len(got.ExcludedIPs) != 1 || got.ExcludedIPs[0] != "10.0.0.0/8" || !got.CreatedAt.Equal(want.CreatedAt) {
			t.Fatalf("%s 로 읽은 값 = %+v", name, got)
		}
	}
	// 같은 ID 로 다시 저장하면 바뀐다. 만든 시각은 유지한다.
	upd := want
	upd.Name, upd.CounterEnabled, upd.CreatedAt = "새 이름", false, time.Unix(1, 0)
	inTx(t, s, func(ctx context.Context, tx store.Tx) error { return tx.UpsertSite(ctx, upd) })
	got, _ := s.Reader().GetSite(ctx, "s1")
	if got.Name != "새 이름" || got.CounterEnabled || !got.CreatedAt.Equal(want.CreatedAt) {
		t.Fatalf("수정 뒤 = %+v", got)
	}
	if all, err := s.Reader().SelectSites(ctx); err != nil || len(all) != 1 {
		t.Fatalf("SelectSites = %v, %v", all, err)
	}
}

func TestSiteNotFound(t *testing.T) {
	s, _ := open(t)
	_, err := s.Reader().GetSiteByCode(context.Background(), "none")
	if !errors.Is(err, model.ErrSiteNotFound) {
		t.Fatalf("err = %v, want SITE_NOT_FOUND", err)
	}
}

func TestApplyAccumulates(t *testing.T) {
	ctx := context.Background()
	s, _ := open(t)
	h0 := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	key := func(path string, ev bool, h time.Time) model.PageKey {
		return model.PageKey{SiteID: "s1", Path: path, IsEvent: ev, Hour: h.Unix()}
	}
	d := func(n int64) model.Delta {
		return model.Delta{
			Pages: map[model.PageKey]model.Count{
				key("/a", false, h0): {Views: n}, key("", false, h0): {Views: n}, key("click", true, h0): {Views: n},
				key("/a", false, h0.Add(time.Hour)): {Views: 1},
			},
			Totals: map[model.TotalKey]model.Count{{SiteID: "s1", Path: "/a"}: {Views: n}, {SiteID: "s1"}: {Views: n}},
		}
	}
	inTx(t, s, func(ctx context.Context, tx store.Tx) error { return tx.UpsertSite(ctx, testSite()) })
	for _, n := range []int64{3, 4} {
		if !inTx(t, s, func(ctx context.Context, tx store.Tx) error { return tx.ApplyDelta(ctx, d(n)) }) {
			t.Fatal("ApplyDelta 가 changed=false")
		}
	}
	rows, err := s.Reader().SelectSeries(ctx, model.Query{SiteID: "s1", Path: "/a", From: h0, To: h0.Add(2 * time.Hour)})
	if err != nil || len(rows) != 2 || rows[0].Views != 7 || rows[1].Views != 2 || !rows[0].Hour.Equal(h0) {
		t.Fatalf("SelectSeries = %+v, %v", rows, err)
	}
	// 범위는 [From, To) 이다.
	rows, _ = s.Reader().SelectSeries(ctx, model.Query{SiteID: "s1", Path: "/a", From: h0, To: h0.Add(time.Hour)})
	if len(rows) != 1 {
		t.Fatalf("[From,To) 범위의 행 수 = %d, want 1", len(rows))
	}
	if ev, _ := s.Reader().SelectSeries(ctx, model.Query{SiteID: "s1", Path: "click", IsEvent: true, From: h0, To: h0.Add(time.Hour)}); len(ev) != 1 || ev[0].Views != 7 {
		t.Fatalf("이벤트 집계 = %+v", ev)
	}
	if site, _ := s.Reader().GetTotal(ctx, "s1", ""); site.Views != 7 {
		t.Fatalf("사이트 전체 누적 = %+v", site)
	}
	if none, err := s.Reader().GetTotal(ctx, "s1", "/none"); err != nil || none != (model.Count{}) {
		t.Fatalf("없는 경로의 누적 = %+v, %v", none, err)
	}
}

func TestTxRollbackAndChanged(t *testing.T) {
	ctx := context.Background()
	s, _ := open(t)
	boom := errors.New("boom")
	changed, err := s.RunTx(ctx, func(ctx context.Context, tx store.Tx) error {
		if err := tx.UpsertSite(ctx, testSite()); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) || changed {
		t.Fatalf("실패한 트랜잭션: changed=%v err=%v", changed, err)
	}
	if _, err := s.Reader().GetSite(ctx, "s1"); !errors.Is(err, model.ErrSiteNotFound) {
		t.Fatalf("롤백했는데 사이트가 남음: %v", err)
	}
	if inTx(t, s, func(ctx context.Context, tx store.Tx) error { _, err := tx.SelectSites(ctx); return err }) {
		t.Fatal("읽기만 했는데 changed 가 참이다")
	}
}

func TestMigrationIsIdempotentAndRefusesNewerSchema(t *testing.T) {
	ctx := context.Background()
	s, path := open(t)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s2, err := Open(ctx, path) // 이미 최신이면 다시 적용하지 않는다
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dbs.Exec(ctx, s2.db, `PRAGMA user_version = 99`, nil); err != nil {
		t.Fatal(err)
	}
	_ = s2.Close()
	if _, err := Open(ctx, path); err == nil {
		t.Fatal("더 새로운 스키마의 DB 를 열었다")
	}
}

func TestPersistsAcrossReopen(t *testing.T) {
	ctx := context.Background()
	s, path := open(t)
	inTx(t, s, func(ctx context.Context, tx store.Tx) error { return tx.UpsertSite(ctx, testSite()) })
	_ = s.Close()
	s2, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if _, err := s2.Reader().GetSite(ctx, "s1"); err != nil {
		t.Fatalf("다시 열었는데 사이트가 없다: %v", err)
	}
	if err := s2.Ping(ctx); err != nil {
		t.Fatal(err)
	}
}
