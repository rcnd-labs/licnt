// Package stats 는 통계와 카운터를 조회한다. DB 의 값에 히트 버퍼의 미반영분을 합친다. DB 에 쓰지 않는다.
package stats

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/rcnd-labs/rcnd-common/clocks"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
	"github.com/gtcheols/rcnd-licnt/internal/service/hit"
)

// 순위 조회의 범위.
const (
	DefaultLimit = 10
	MaxLimit     = 100
)

// Repo 는 사이트를 읽는 데 쓴다.
type Repo interface {
	Read(ctx context.Context, fn func(ctx context.Context, rd store.Reader) error) error
}

// Viewer 는 DB 값과 미반영분을 함께 읽는다. *hit.Recorder 가 구현한다.
type Viewer interface {
	View(ctx context.Context, siteID string, fn func(ctx context.Context, rd store.Reader, pending model.Delta) error) error
}

// Service 는 통계 조회이다.
type Service struct {
	// DetailRetentionDays 는 사이트 정보에 알려 줄 상세 보관 일수이다. 0 은 기본값이다.
	DetailRetentionDays int

	repo   Repo
	viewer Viewer
	clock  clocks.Clock
}

// New 는 Service 를 만든다. clock 이 nil 이면 실제 시계이다.
func New(repo Repo, viewer Viewer, clock clocks.Clock) *Service {
	if clock == nil {
		clock = clocks.SystemClock()
	}
	return &Service{repo: repo, viewer: viewer, clock: clock}
}

// Query 는 통계 조회의 공통 조건이다. 값을 비우면 기본값(오늘 포함 7일, 사이트 전체)이다.
type Query struct {
	SiteID string
	From   string // 사이트 시간대의 YYYY-MM-DD
	To     string
	Path   string
}

// Page 는 순위의 범위이다. Limit 이 0 이면 기본값이다.
type Page struct {
	Limit, Offset int
}

// Info 는 사이트의 기본 정보이다.
type Info struct {
	Site       model.Site
	HasData    bool
	DetailDays int
}

// Point 는 추이의 한 구간이다. Time 은 사이트 시간대의 구간 시작이다.
type Point struct {
	Time time.Time
	model.Count
}

// Summary 는 합계와 추이이다.
type Summary struct {
	From, To string
	Hourly   bool // 참이면 Series 는 시간 단위, 거짓이면 일 단위
	Total    model.Count
	Series   []Point
	// DetailFrom 은 기간에 합친 날짜가 있을 때만 채운다. 이 날짜 앞은 일 단위로만 남아 있다.
	DetailFrom string
}

// Ranking 은 순위의 한 쪽이다. Total 은 자르기 전 전체의 합이다.
type Ranking[T any] struct {
	Total   model.Count
	Items   []T
	HasMore bool
	// DetailFrom 은 경로 필터의 항목 순위가 이 날짜부터의 합계일 때만 채운다.
	DetailFrom string
}

// Counter 는 카운터 조회의 결과이다.
type Counter struct {
	Today, Total model.Count
}

// Visits 는 사이트 목록의 방문 요약이다.
type Visits struct {
	Today, Week, Total int64
}

func plus(a, b model.Count) model.Count {
	return model.Count{Views: a.Views + b.Views, Visits: a.Visits + b.Visits}
}

func (s *Service) site(ctx context.Context, siteID string) (site model.Site, err error) {
	err = s.repo.Read(ctx, func(ctx context.Context, rd store.Reader) error {
		site, err = rd.GetSite(ctx, siteID)
		return err
	})
	return site, err
}

// scope 는 조회 조건의 사이트, 기간, 경로를 정한다.
func (s *Service) scope(ctx context.Context, q Query) (model.Site, period, string, error) {
	site, err := s.site(ctx, q.SiteID)
	if err != nil {
		return site, period{}, "", err
	}
	p, err := newPeriod(s.clock.Now(), location(site), q.From, q.To)
	if err != nil {
		return site, p, "", err
	}
	path := ""
	if q.Path != "" {
		path, err = hit.NormalizePath(q.Path)
	}
	return site, p, path, err
}

// hours 는 기간의 시간 단위 집계(DB + 미반영분)를 UTC 정시별로 읽는다.
func hours(ctx context.Context, rd store.Reader, pending model.Delta, siteID, path string, p period) (map[int64]model.Count, error) {
	from, to := p.bounds()
	rows, err := rd.SelectSeries(ctx, model.Query{SiteID: siteID, Path: path, From: from, To: to})
	if err != nil {
		return nil, err
	}
	out := make(map[int64]model.Count, len(rows))
	for _, r := range rows {
		out[r.Hour.Unix()] = r.Count
	}
	for k, c := range pending.Pages {
		if !k.IsEvent && k.Path == path && p.contains(k.Hour) {
			out[k.Hour] = plus(out[k.Hour], c)
		}
	}
	return out, nil
}

func sum(m map[int64]model.Count) (total model.Count) {
	for _, c := range m {
		total = plus(total, c)
	}
	return total
}

// Info 는 사이트의 정보와 수집한 데이터가 있는지를 돌려준다.
func (s *Service) Info(ctx context.Context, siteID string) (Info, error) {
	site, err := s.site(ctx, siteID)
	if err != nil {
		return Info{}, err
	}
	info := Info{Site: site, DetailDays: cmp.Or(s.DetailRetentionDays, hit.DefaultDetailDays)}
	err = s.viewer.View(ctx, siteID, func(ctx context.Context, rd store.Reader, pending model.Delta) error {
		total, err := rd.GetTotal(ctx, siteID, "")
		if err != nil {
			return err
		}
		info.HasData = total.Views > 0 || pending.Totals[model.TotalKey{SiteID: siteID}].Views > 0
		if info.HasData {
			return nil
		}
		// 누적 카운터가 없어도 시간 집계가 있으면 기록이 있는 것이다. (월별 보관 파일은 누적 카운터를 담지 않는다)
		_, info.HasData, err = rd.GetFirstHour(ctx, siteID, time.Unix(0, 0))
		return err
	})
	return info, err
}

// Summary 는 기간의 합계와 추이를 돌려준다. 값이 없는 구간은 0 이다.
func (s *Service) Summary(ctx context.Context, q Query) (Summary, error) {
	site, p, path, err := s.scope(ctx, q)
	if err != nil {
		return Summary{}, err
	}
	var byHour map[int64]model.Count
	err = s.viewer.View(ctx, site.SiteID, func(ctx context.Context, rd store.Reader, pending model.Delta) error {
		byHour, err = hours(ctx, rd, pending, site.SiteID, path, p)
		return err
	})
	if err != nil {
		return Summary{}, err
	}

	out := Summary{
		From: p.first.Format(time.DateOnly), To: p.last.Format(time.DateOnly),
		Hourly: p.hourly(), Total: sum(byHour),
	}
	if out.From < site.DetailFrom {
		out.Hourly, out.DetailFrom = false, site.DetailFrom
	}
	loc := location(site)
	from, to := p.bounds()
	// 첫 UTC 정시부터 센다. UTC 와의 차이가 시간 단위가 아닌 시간대는 날짜 경계가 1시간 안에서 어긋난다.
	first := from.UTC().Truncate(time.Hour)
	if first.Before(from) {
		first = first.Add(time.Hour)
	}
	for t := first; t.Before(to); t = t.Add(time.Hour) {
		start := t.In(loc)
		if !out.Hourly {
			start = midnight(start)
		}
		if n := len(out.Series); n == 0 || !out.Series[n-1].Time.Equal(start) {
			out.Series = append(out.Series, Point{Time: start})
		}
		last := &out.Series[len(out.Series)-1]
		last.Count = plus(last.Count, byHour[t.Unix()])
	}
	return out, nil
}

func checkPage(p Page) (Page, error) {
	if p.Limit == 0 {
		p.Limit = DefaultLimit
	}
	if p.Limit < 1 || p.Limit > MaxLimit || p.Offset < 0 {
		return p, badRequest("limit must be 1..100 and offset must not be negative")
	}
	return p, nil
}

// rank 는 키별 합계를 페이지뷰가 많은 순(같으면 방문, 키)으로 정렬해 자른다.
func rank[T any](m map[string]model.Count, pg Page, item func(string, model.Count) T) Ranking[T] {
	keys := make([]string, 0, len(m))
	var out Ranking[T]
	for k, c := range m {
		keys = append(keys, k)
		out.Total = plus(out.Total, c)
	}
	slices.SortFunc(keys, func(a, b string) int {
		return cmp.Or(cmp.Compare(m[b].Views, m[a].Views), cmp.Compare(m[b].Visits, m[a].Visits), cmp.Compare(a, b))
	})
	out.Items = []T{}
	if pg.Offset >= len(keys) {
		return out
	}
	keys = keys[pg.Offset:]
	if len(keys) > pg.Limit {
		keys, out.HasMore = keys[:pg.Limit], true
	}
	for _, k := range keys {
		out.Items = append(out.Items, item(k, m[k]))
	}
	return out
}

// Paths 는 경로(event 가 참이면 이벤트 이름)의 순위를 돌려준다. 경로 필터는 받지 않는다.
func (s *Service) Paths(ctx context.Context, q Query, event bool, pg Page) (Ranking[model.PathRow], error) {
	var none Ranking[model.PathRow]
	pg, err := checkPage(pg)
	if err != nil {
		return none, err
	}
	if q.Path != "" {
		return none, badRequest("path filter is not supported for the path ranking")
	}
	site, p, _, err := s.scope(ctx, q)
	if err != nil {
		return none, err
	}
	byPath := map[string]model.Count{}
	err = s.viewer.View(ctx, site.SiteID, func(ctx context.Context, rd store.Reader, pending model.Delta) error {
		from, to := p.bounds()
		rows, err := rd.SelectPaths(ctx, model.Query{SiteID: site.SiteID, IsEvent: event, From: from, To: to})
		if err != nil {
			return err
		}
		for _, r := range rows {
			byPath[r.Path] = r.Count
		}
		for k, c := range pending.Pages {
			if k.IsEvent == event && k.Path != "" && p.contains(k.Hour) {
				byPath[k.Path] = plus(byPath[k.Path], c)
			}
		}
		return nil
	})
	if err != nil {
		return none, err
	}
	return rank(byPath, pg, func(k string, c model.Count) model.PathRow { return model.PathRow{Path: k, Count: c} }), nil
}

// Dimension 은 항목 값의 순위를 돌려준다.
func (s *Service) Dimension(ctx context.Context, q Query, kind model.Kind, pg Page) (Ranking[model.ValueRow], error) {
	var none Ranking[model.ValueRow]
	pg, err := checkPage(pg)
	if err != nil {
		return none, err
	}
	switch kind {
	case model.KindReferrer, model.KindCampaign, model.KindBrowser, model.KindOS, model.KindSize, model.KindLanguage:
	default:
		return none, badRequest("unknown dimension")
	}
	site, p, path, err := s.scope(ctx, q)
	if err != nil {
		return none, err
	}
	dq := model.DimQuery{SiteID: site.SiteID, Path: path, Kind: kind,
		FromDay: p.first.Format(time.DateOnly), ToDay: p.last.Format(time.DateOnly)}
	byValue := map[string]model.Count{}
	err = s.viewer.View(ctx, site.SiteID, func(ctx context.Context, rd store.Reader, pending model.Delta) error {
		rows, err := rd.SelectDimension(ctx, dq)
		if err != nil {
			return err
		}
		for _, r := range rows {
			byValue[r.Value] = r.Count
		}
		for k, c := range pending.Dims {
			if k.Kind == kind && k.Path == path && k.Day >= dq.FromDay && k.Day <= dq.ToDay {
				byValue[k.Value] = plus(byValue[k.Value], c)
			}
		}
		return nil
	})
	if err != nil {
		return none, err
	}
	out := rank(byValue, pg, func(k string, c model.Count) model.ValueRow { return model.ValueRow{Value: k, Count: c} })
	if path != "" && dq.FromDay < site.DetailFrom {
		out.DetailFrom = site.DetailFrom
	}
	return out, nil
}

// counter 는 사이트(경로)의 오늘과 누적 값이다.
func (s *Service) counter(ctx context.Context, site model.Site, path string) (out Counter, week model.Count, err error) {
	now := s.clock.Now()
	loc := location(site)
	today := period{first: midnight(now.In(loc)), last: midnight(now.In(loc))}
	last7 := period{first: today.last.AddDate(0, 0, -(defaultDays - 1)), last: today.last}
	err = s.viewer.View(ctx, site.SiteID, func(ctx context.Context, rd store.Reader, pending model.Delta) error {
		byHour, err := hours(ctx, rd, pending, site.SiteID, path, last7)
		if err != nil {
			return err
		}
		week = sum(byHour)
		for h, c := range byHour {
			if today.contains(h) {
				out.Today = plus(out.Today, c)
			}
		}
		total, err := rd.GetTotal(ctx, site.SiteID, path)
		out.Total = plus(total, pending.Totals[model.TotalKey{SiteID: site.SiteID, Path: path}])
		return err
	})
	return out, week, err
}

// Visits 는 사이트의 오늘, 최근 7일, 누적 방문 수를 돌려준다.
func (s *Service) Visits(ctx context.Context, site model.Site) (Visits, error) {
	c, week, err := s.counter(ctx, site, "")
	return Visits{Today: c.Today.Visits, Week: week.Visits, Total: c.Total.Visits}, err
}

// CounterSite 는 사이트 코드의 사이트를 읽는다. 카운터를 공개하지 않은 사이트는 없는 것으로 알린다.
func (s *Service) CounterSite(ctx context.Context, code string) (site model.Site, err error) {
	if code == "" {
		return site, badRequest("site_code is required")
	}
	err = s.repo.Read(ctx, func(ctx context.Context, rd store.Reader) error {
		site, err = rd.GetSiteByCode(ctx, code)
		return err
	})
	if err == nil && !site.CounterEnabled {
		return model.Site{}, model.ErrSiteNotFound
	}
	return site, err
}

// Counter 는 오늘과 누적의 페이지뷰·방문 수를 돌려준다. 히트를 기록하지 않는다. path 를 비우면 사이트 전체이다.
func (s *Service) Counter(ctx context.Context, site model.Site, path string) (Counter, error) {
	if path != "" {
		var err error
		if path, err = hit.NormalizePath(path); err != nil {
			return Counter{}, err
		}
	}
	c, _, err := s.counter(ctx, site, path)
	return c, err
}
