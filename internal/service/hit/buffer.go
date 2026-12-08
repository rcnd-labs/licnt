package hit

import (
	"time"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

func newDelta() model.Delta {
	return model.Delta{
		Pages: map[model.PageKey]model.Count{}, Totals: map[model.TotalKey]model.Count{},
		Dims: map[model.DimKey]model.Count{},
	}
}

func bump[K comparable](m map[K]model.Count, k K, visit bool) {
	c := m[k]
	c.Views++
	if visit {
		c.Visits++
	}
	m[k] = c
}

// add 는 한 히트를 path(빈 값이면 사이트 전체)의 행에 더한다.
// 이벤트는 시간 단위 집계에만 남긴다. 누적 카운터와 항목 집계는 페이지뷰만 센다.
func add(d model.Delta, h model.Hit, path string, visit bool) {
	bump(d.Pages, model.PageKey{SiteID: h.SiteID, Path: path, IsEvent: h.Event, Hour: h.At.UTC().Truncate(time.Hour).Unix()}, visit)
	if h.Event {
		return
	}
	bump(d.Totals, model.TotalKey{SiteID: h.SiteID, Path: path}, visit)

	loc := h.Location
	if loc == nil {
		loc = time.UTC
	}
	day := h.At.In(loc).Format(time.DateOnly)
	for _, dim := range []struct {
		kind  model.Kind
		value string
	}{
		{model.KindReferrer, h.Referrer}, // 빈 값은 직접 방문이다
		{model.KindCampaign, h.Campaign},
		{model.KindBrowser, h.Browser},
		{model.KindOS, h.OS},
		{model.KindSize, h.Size},
		{model.KindLanguage, h.Language},
	} {
		if dim.value == "" && dim.kind != model.KindReferrer {
			continue
		}
		bump(d.Dims, model.DimKey{SiteID: h.SiteID, Kind: dim.kind, Path: path, Day: day, Value: dim.value}, visit)
	}
}
