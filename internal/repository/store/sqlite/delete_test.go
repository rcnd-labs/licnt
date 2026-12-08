package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

// 사이트를 지우면 그 사이트의 집계, 누적 값, 방문자 해시만 사라진다.
func TestDeleteSiteRemovesOnlyItsData(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	hour := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	_, err = st.RunTx(ctx, func(ctx context.Context, tx store.Tx) error {
		for _, id := range []string{"a", "b"} {
			if err := tx.UpsertSite(ctx, model.Site{SiteID: id, SiteCode: id, CreatedAt: hour}); err != nil {
				return err
			}
			one := model.Count{Views: 1, Visits: 1}
			if err := tx.ApplyDelta(ctx, model.Delta{
				Pages:  map[model.PageKey]model.Count{{SiteID: id, Path: "/p", Hour: hour.Unix()}: one},
				Totals: map[model.TotalKey]model.Count{{SiteID: id}: one},
				Dims:   map[model.DimKey]model.Count{{SiteID: id, Kind: model.KindOS, Day: "2026-12-01", Value: "x"}: one},
			}); err != nil {
				return err
			}
			if err := tx.UpsertVisit(ctx, model.Visit{SiteID: id, Hash: []byte("h"), ExpiresAt: hour.Add(time.Hour)}); err != nil {
				return err
			}
		}
		return tx.DeleteSite(ctx, "a")
	})
	if err != nil {
		t.Fatal(err)
	}

	rd := st.Reader()
	for id, want := range map[string]int{"a": 0, "b": 1} {
		q := model.Query{SiteID: id, From: hour, To: hour.Add(time.Hour)}
		paths, err1 := rd.SelectPaths(ctx, q)
		values, err2 := rd.SelectDimension(ctx, model.DimQuery{SiteID: id, Kind: model.KindOS, FromDay: "2026-12-01", ToDay: "2026-12-01"})
		total, err3 := rd.GetTotal(ctx, id, "")
		seen, err4 := rd.ExistsVisit(ctx, id, "", false, [][]byte{[]byte("h")}, hour)
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
			t.Fatal(err1, err2, err3, err4)
		}
		if len(paths) != want || len(values) != want || total.Views != int64(want) || seen != (want == 1) {
			t.Errorf("%s: paths=%d values=%d total=%d visit=%v", id, len(paths), len(values), total.Views, seen)
		}
	}
}
