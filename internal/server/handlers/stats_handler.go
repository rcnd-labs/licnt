package handlers

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/service/stats"
)

// StatsQuery 는 통계 조회이다. *stats.Service 가 구현한다.
type StatsQuery interface {
	Info(ctx context.Context, siteID string) (stats.Info, error)
	Summary(ctx context.Context, q stats.Query) (stats.Summary, error)
	Paths(ctx context.Context, q stats.Query, event bool, pg stats.Page) (stats.Ranking[model.PathRow], error)
	Export(ctx context.Context, q stats.Query) (stats.Export, error)
	Dimension(ctx context.Context, q stats.Query, kind model.Kind, pg stats.Page) (stats.Ranking[model.ValueRow], error)
}

// Stats 는 통계(stats) 그룹의 핸들러이다.
type Stats struct{ stats StatsQuery }

// NewStats 는 통계 핸들러를 만든다.
func NewStats(s StatsQuery) *Stats { return &Stats{stats: s} }

type countJSON struct {
	Views  int64 `json:"views"`
	Visits int64 `json:"visits"`
}

func toCount(c model.Count) countJSON { return countJSON{Views: c.Views, Visits: c.Visits} }

func (h *Stats) query(c *echo.Context) stats.Query {
	q := c.Request().URL.Query()
	return stats.Query{SiteID: c.Param("siteId"), From: q.Get("from"), To: q.Get("to"), Path: q.Get("path")}
}

// page 는 limit, offset 을 읽는다. 없으면 0(기본값)이다.
func (h *Stats) page(c *echo.Context) (stats.Page, error) {
	var pg stats.Page
	for name, dst := range map[string]*int{"limit": &pg.Limit, "offset": &pg.Offset} {
		v := c.Request().URL.Query().Get(name)
		if v == "" {
			continue
		}
		n, err := strconv.Atoi(v)
		if err != nil || (name == "limit" && n < 1) {
			return pg, model.NewError(model.CodeBadRequest, "invalid "+name, err)
		}
		*dst = n
	}
	return pg, nil
}

// GetSiteInfo 는 사이트 이름, 도메인, 시간대와 수집 여부를 돌려준다.
func (h *Stats) GetSiteInfo(c *echo.Context) error {
	info, err := h.stats.Info(c.Request().Context(), c.Param("siteId"))
	if err != nil {
		return WriteError(c, err)
	}
	return c.JSON(http.StatusOK, map[string]any{
		"site_id": info.Site.SiteID, "name": info.Site.Name, "domain": info.Site.Domain,
		"timezone": info.Site.Timezone, "has_data": info.HasData, "detail_retention_days": info.DetailDays,
	})
}

type pointJSON struct {
	Time   string `json:"time"` // 시간 단위는 RFC 3339, 일 단위는 YYYY-MM-DD (사이트 시간대)
	Views  int64  `json:"views"`
	Visits int64  `json:"visits"`
}

// GetSummary 는 합계와 추이를 돌려준다.
func (h *Stats) GetSummary(c *echo.Context) error {
	s, err := h.stats.Summary(c.Request().Context(), h.query(c))
	if err != nil {
		return WriteError(c, err)
	}
	unit, layout := "day", time.DateOnly
	if s.Hourly {
		unit, layout = "hour", time.RFC3339
	}
	series := make([]pointJSON, 0, len(s.Series))
	for _, p := range s.Series {
		series = append(series, pointJSON{Time: p.Time.Format(layout), Views: p.Views, Visits: p.Visits})
	}
	out := map[string]any{"from": s.From, "to": s.To, "total": toCount(s.Total), "unit": unit, "series": series}
	if s.DetailFrom != "" {
		out["detail_from"] = s.DetailFrom
	}
	return c.JSON(http.StatusOK, out)
}

type pathJSON struct {
	Path   string `json:"path"`
	Views  int64  `json:"views"`
	Visits int64  `json:"visits"`
}

// ListPaths 는 경로 또는 이벤트의 순위를 돌려준다.
func (h *Stats) ListPaths(c *echo.Context) error {
	pg, err := h.page(c)
	if err != nil {
		return WriteError(c, err)
	}
	event := false
	if v := c.Request().URL.Query().Get("event"); v != "" {
		if event, err = strconv.ParseBool(v); err != nil {
			return WriteError(c, model.NewError(model.CodeBadRequest, "invalid event", err))
		}
	}
	r, err := h.stats.Paths(c.Request().Context(), h.query(c), event, pg)
	if err != nil {
		return WriteError(c, err)
	}
	items := make([]pathJSON, 0, len(r.Items))
	for _, it := range r.Items {
		items = append(items, pathJSON{Path: it.Path, Views: it.Views, Visits: it.Visits})
	}
	return c.JSON(http.StatusOK, map[string]any{"items": items, "has_more": r.HasMore})
}

type valueJSON struct {
	Value  string `json:"value"`
	Views  int64  `json:"views"`
	Visits int64  `json:"visits"`
}

// ListDimension 은 항목 값의 순위를 돌려준다.
func (h *Stats) ListDimension(c *echo.Context) error {
	pg, err := h.page(c)
	if err != nil {
		return WriteError(c, err)
	}
	r, err := h.stats.Dimension(c.Request().Context(), h.query(c), model.Kind(c.Param("kind")), pg)
	if err != nil {
		return WriteError(c, err)
	}
	items := make([]valueJSON, 0, len(r.Items))
	for _, it := range r.Items {
		items = append(items, valueJSON{Value: it.Value, Views: it.Views, Visits: it.Visits})
	}
	out := map[string]any{"total": toCount(r.Total), "items": items, "has_more": r.HasMore}
	if r.DetailFrom != "" {
		out["detail_from"] = r.DetailFrom
	}
	return c.JSON(http.StatusOK, out)
}
