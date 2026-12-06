package hit

import "github.com/gtcheols/rcnd-licnt/internal/base/model"

func newDelta() model.Delta {
	return model.Delta{Pages: map[model.PageKey]model.Count{}, Totals: map[model.TotalKey]model.Count{}}
}

// addView 는 페이지뷰 하나를 더한다. 사이트 전체 행은 페이지뷰만 세며 이벤트를 포함하지 않는다.
// 누적 카운터도 이벤트를 담지 않는다. (M2 는 방문 수를 세지 않는다)
func addView(d model.Delta, siteID, path string, event bool, hour int64) {
	add := func(k model.PageKey) {
		c := d.Pages[k]
		c.Views++
		d.Pages[k] = c
	}
	add(model.PageKey{SiteID: siteID, Path: path, IsEvent: event, Hour: hour})
	if event {
		return
	}
	add(model.PageKey{SiteID: siteID, Hour: hour})
	for _, p := range []string{path, ""} {
		k := model.TotalKey{SiteID: siteID, Path: p}
		c := d.Totals[k]
		c.Views++
		d.Totals[k] = c
	}
}

// merge 는 src 를 dst 에 더한다.
func merge(dst, src model.Delta) {
	for k, c := range src.Pages {
		v := dst.Pages[k]
		v.Views += c.Views
		v.Visits += c.Visits
		dst.Pages[k] = v
	}
	for k, c := range src.Totals {
		v := dst.Totals[k]
		v.Views += c.Views
		v.Visits += c.Visits
		dst.Totals[k] = v
	}
}

// dropSite 는 한 사이트의 집계를 뺀다.
func dropSite(d model.Delta, siteID string) {
	for k := range d.Pages {
		if k.SiteID == siteID {
			delete(d.Pages, k)
		}
	}
	for k := range d.Totals {
		if k.SiteID == siteID {
			delete(d.Totals, k)
		}
	}
}

func siteIDs(d model.Delta) map[string]struct{} {
	ids := map[string]struct{}{}
	for k := range d.Pages {
		ids[k.SiteID] = struct{}{}
	}
	for k := range d.Totals {
		ids[k.SiteID] = struct{}{}
	}
	return ids
}
