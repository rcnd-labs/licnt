package sqlite

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

func monthDelta(site, path, value string, at time.Time) model.Delta {
	one := model.Count{Views: 1, Visits: 1}
	day := at.Format(time.DateOnly)
	return model.Delta{
		Pages:  map[model.PageKey]model.Count{{SiteID: site, Path: path, Hour: at.Unix()}: one, {SiteID: site, Hour: at.Unix()}: one},
		Totals: map[model.TotalKey]model.Count{{SiteID: site, Path: path}: one},
		Dims: map[model.DimKey]model.Count{
			{SiteID: site, Kind: model.KindBrowser, Day: day, Value: value}:             one,
			{SiteID: site, Kind: model.KindBrowser, Path: path, Day: day, Value: value}: one,
		},
	}
}

// 보관 파일은 그 달의 행만 담고, 서비스 DB 와 같은 스키마이며 사이트 설정의 비공개 값은 담지 않는다.
func TestExportMonthKeepsOnlyThatMonth(t *testing.T) {
	ctx := context.Background()
	s, _ := open(t)
	site := testSite()
	site.Timezone = "Asia/Seoul"
	site.ExcludedIPs = []string{"10.0.0.1"}
	inTx(t, s, func(ctx context.Context, tx store.Tx) error { return tx.UpsertSite(ctx, site) })
	// 서울 시간대 기준 11월 마지막 날 23시(UTC 14시)와 12월 첫날 0시(UTC 15시)
	nov := time.Date(2026, 11, 30, 14, 0, 0, 0, time.UTC)
	dec := time.Date(2026, 11, 30, 15, 0, 0, 0, time.UTC)
	inTx(t, s, func(ctx context.Context, tx store.Tx) error {
		if err := tx.ApplyDelta(ctx, monthDelta(site.SiteID, "/nov", "Firefox", nov)); err != nil {
			return err
		}
		return tx.ApplyDelta(ctx, monthDelta(site.SiteID, "/dec", "Chrome", dec))
	})
	// 서울 시간대의 날짜로 나누므로 dim 의 day 도 같은 날짜 기준이다. (위 델타는 UTC 날짜를 쓰므로 11-30 둘 다)
	path := filepath.Join(t.TempDir(), "2026-11.db")
	n, err := s.Reader().ExportMonth(ctx, "2026-11", path)
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("expected rows")
	}
	a, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if got := rowsOf(t, a, "page_stat"); got != 2 { // /nov 과 사이트 전체 한 행. 12월 0시(서울)의 행은 12월
		t.Fatalf("page_stat rows = %d, want 2", got)
	}
	if got := rowsOf(t, a, "total_counter"); got != 0 {
		t.Fatalf("total_counter rows = %d, want 0", got)
	}
	got, err := a.Reader().GetSite(ctx, site.SiteID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != site.Name || got.Timezone != "Asia/Seoul" || len(got.ExcludedIPs) != 0 {
		t.Fatalf("site in archive = %+v", got)
	}
	// 같은 번호로 읽혀 같은 화면이 나온다.
	rows, err := a.Reader().SelectPaths(ctx, model.Query{SiteID: site.SiteID, From: nov.Add(-time.Hour), To: nov.Add(time.Hour)})
	if err != nil || len(rows) != 1 || rows[0].Path != "/nov" {
		t.Fatalf("paths = %+v, %v", rows, err)
	}
}

func TestExportMonthWithoutRowsMakesNoFile(t *testing.T) {
	ctx := context.Background()
	s, _ := open(t)
	inTx(t, s, func(ctx context.Context, tx store.Tx) error { return tx.UpsertSite(ctx, testSite()) })
	path := filepath.Join(t.TempDir(), "2026-01.db")
	n, err := s.Reader().ExportMonth(ctx, "2026-01", path)
	if err != nil || n != 0 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("file must not exist: %v", err)
	}
}

func TestArchiveRecord(t *testing.T) {
	ctx := context.Background()
	s, _ := open(t)
	at := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	for _, m := range []string{"2026-10", "2026-09", "2026-10"} { // 중복은 무시한다
		inTx(t, s, func(ctx context.Context, tx store.Tx) error { return tx.InsertArchive(ctx, m, at) })
	}
	got, err := s.Reader().SelectArchives(ctx)
	if err != nil || len(got) != 2 || got[0] != "2026-09" || got[1] != "2026-10" {
		t.Fatalf("archives = %v, %v", got, err)
	}
}
