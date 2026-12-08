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
