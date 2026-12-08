package stats

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

// Export 는 내보낼 집계이다. Rows 는 날짜, 페이지뷰 먼저, 경로 순이다.
type Export struct {
	From, To string
	Rows     []model.ExportRow
}

// Export 는 기간의 집계를 사이트 시간대의 날짜와 경로(이벤트이면 이름)별로 돌려준다.
// 경로 필터가 있으면 그 경로의 페이지뷰만 담는다.
func (s *Service) Export(ctx context.Context, q Query) (Export, error) {
	site, p, path, err := s.scope(ctx, q)
	if err != nil {
		return Export{}, err
	}
	type key struct {
		date, path string
		event      bool
	}
	loc := location(site)
	sums := map[key]model.Count{}
	add := func(hour time.Time, path string, event bool, c model.Count) {
		k := key{hour.In(loc).Format(time.DateOnly), path, event}
		sums[k] = plus(sums[k], c)
	}
	err = s.viewer.View(ctx, site.SiteID, func(ctx context.Context, rd store.Reader, pending model.Delta) error {
		from, to := p.bounds()
		rows, err := rd.SelectPageRows(ctx, model.Query{SiteID: site.SiteID, Path: path, From: from, To: to})
		if err != nil {
			return err
		}
		for _, r := range rows {
			add(r.Hour, r.Path, r.IsEvent, r.Count)
		}
		for k, c := range pending.Pages {
			if k.Path != "" && p.contains(k.Hour) && (path == "" || (k.Path == path && !k.IsEvent)) {
				add(time.Unix(k.Hour, 0), k.Path, k.IsEvent, c)
			}
		}
		return nil
	})
	if err != nil {
		return Export{}, err
	}
	out := Export{From: p.first.Format(time.DateOnly), To: p.last.Format(time.DateOnly), Rows: make([]model.ExportRow, 0, len(sums))}
	for k, c := range sums {
		out.Rows = append(out.Rows, model.ExportRow{Date: k.date, Path: k.path, IsEvent: k.event, Count: c})
	}
	rank := func(event bool) int {
		if event {
			return 1
		}
		return 0
	}
	slices.SortFunc(out.Rows, func(a, b model.ExportRow) int {
		return cmp.Or(cmp.Compare(a.Date, b.Date), cmp.Compare(rank(a.IsEvent), rank(b.IsEvent)), cmp.Compare(a.Path, b.Path))
	})
	return out, nil
}
