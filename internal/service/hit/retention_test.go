package hit

import (
	"context"
	"testing"
	"time"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

func TestFlushPrunesExpiredStats(t *testing.T) {
	seoul, err := time.LoadLocation("Asia/Seoul")
	if err != nil {
		t.Fatal(err)
	}
	s := model.Site{SiteID: "s1", SiteCode: "code1", Timezone: "Asia/Seoul", RetentionDays: 2}
	repo := newFakeRepo(t, s)
	// t0 는 서울의 12-06 19:30 이다. 보관 2일이면 12-04 00:00(서울)부터 남는다.
	old := time.Date(2026, 12, 3, 23, 0, 0, 0, seoul)
	kept := time.Date(2026, 12, 4, 0, 0, 0, 0, seoul)
	one := model.Count{Views: 1, Visits: 1}
	repo.tx(t, func(ctx context.Context, tx store.Tx) error {
		d := model.Delta{
			Pages:  map[model.PageKey]model.Count{},
			Totals: map[model.TotalKey]model.Count{{SiteID: "s1"}: {Views: 2, Visits: 2}},
			Dims:   map[model.DimKey]model.Count{},
		}
		for _, at := range []time.Time{old, kept} {
			d.Pages[model.PageKey{SiteID: "s1", Hour: at.Unix()}] = one
			d.Dims[model.DimKey{SiteID: "s1", Kind: model.KindOS, Day: at.Format(time.DateOnly), Value: "x"}] = one
		}
		return tx.ApplyDelta(ctx, d)
	})
	h, _ := newRec(t, repo, nil)
	rec(t, h, "/a", false)
	if err := h.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}

	got := repo.series(t, "s1", "", false)
	if _, ok := got[old.Unix()]; ok {
		t.Error("보관 기간이 지난 시간 집계가 남았다")
	}
	if _, ok := got[kept.Unix()]; !ok {
		t.Error("보관 기간 안의 시간 집계가 지워졌다")
	}
	values, err := repo.db.Reader().SelectDimension(context.Background(), model.DimQuery{
		SiteID: "s1", Kind: model.KindOS, FromDay: "2026-12-03", ToDay: "2026-12-03",
	})
	if err != nil || len(values) != 0 {
		t.Errorf("지난 항목 집계 = %v, %v", values, err)
	}
	if total := repo.total(t, "s1", ""); total.Views != 3 {
		t.Errorf("누적 = %+v, 지운 집계도 남아야 한다", total)
	}
}

func TestCleanupCompactsDetail(t *testing.T) {
	seoul, err := time.LoadLocation("Asia/Seoul")
	if err != nil {
		t.Fatal(err)
	}
	repo := newFakeRepo(t, model.Site{SiteID: "s1", SiteCode: "code1", Timezone: "Asia/Seoul", RetentionDays: 100})
	// t0 는 서울의 12-06 이다. 상세 2일이면 12-04 앞을 합친다.
	at := func(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 0, 0, 0, seoul) }
	repo.tx(t, func(ctx context.Context, tx store.Tx) error {
		d := model.Delta{Pages: map[model.PageKey]model.Count{}, Totals: map[model.TotalKey]model.Count{}, Dims: map[model.DimKey]model.Count{}}
		// 12-02 의 세 시각(0시, 정오, 23시)과 상세 기간 안인 12-04 의 0시
		for _, h := range []time.Time{at(2, 0), at(2, 12), at(2, 23), at(4, 0)} {
			d.Pages[model.PageKey{SiteID: "s1", Path: "/p", Hour: h.Unix()}] = model.Count{Views: 2, Visits: 1}
		}
		for _, day := range []string{"2026-12-02", "2026-12-04"} {
			for _, path := range []string{"", "/p"} {
				d.Dims[model.DimKey{SiteID: "s1", Kind: model.KindOS, Path: path, Day: day, Value: "x"}] = model.Count{Views: 1}
			}
		}
		return tx.ApplyDelta(ctx, d)
	})
	h, _ := newRec(t, repo, func(o *Options) { o.DetailRetentionDays = 2 })
	flush := func() {
		rec(t, h, "/new", false)
		if err := h.Flush(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	flush()

	got := repo.series(t, "s1", "/p", false)
	want := map[int64]int64{at(2, 12).Unix(): 6, at(4, 0).Unix(): 2}
	if len(got) != len(want) {
		t.Fatalf("시간 집계 = %v", got)
	}
	for hour, views := range want {
		if got[hour].Views != views {
			t.Errorf("%s 의 페이지뷰 = %d, want %d", time.Unix(hour, 0).In(seoul), got[hour].Views, views)
		}
	}
	dim := func(path, day string) int {
		rows, err := repo.db.Reader().SelectDimension(context.Background(),
			model.DimQuery{SiteID: "s1", Kind: model.KindOS, Path: path, FromDay: day, ToDay: day})
		if err != nil {
			t.Fatal(err)
		}
		return len(rows)
	}
	if dim("/p", "2026-12-02") != 0 || dim("", "2026-12-02") != 1 || dim("/p", "2026-12-04") != 1 {
		t.Error("지난 페이지별 항목만 지워야 한다")
	}
	site := func() model.Site {
		s, err := repo.db.Reader().GetSite(context.Background(), "s1")
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if s := site(); s.DetailFrom != "2026-12-03" || s.CleanedDay != "2026-12-06" {
		t.Errorf("진행 = %q, %q", s.DetailFrom, s.CleanedDay)
	}

	// 같은 날에는 다시 정리하지 않는다.
	repo.tx(t, func(ctx context.Context, tx store.Tx) error {
		return tx.ApplyDelta(ctx, model.Delta{Pages: map[model.PageKey]model.Count{{SiteID: "s1", Path: "/q", Hour: at(3, 1).Unix()}: {Views: 1}}})
	})
	flush()
	if _, ok := repo.series(t, "s1", "/q", false)[at(3, 1).Unix()]; !ok {
		t.Error("같은 날에 다시 정리했다")
	}
}
