package handlers

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/service/admin"
	"github.com/gtcheols/rcnd-licnt/internal/service/stats"
)

// SiteAdmin 은 사이트 관리이다. *admin.Service 가 구현한다.
type SiteAdmin interface {
	Sites(ctx context.Context) ([]model.Site, error)
	Site(ctx context.Context, siteID string) (model.Site, error)
	Create(ctx context.Context, in admin.SiteInput) (model.Site, error)
	Update(ctx context.Context, siteID string, in admin.SiteInput) (model.Site, error)
	Delete(ctx context.Context, siteID string) error
}

// VisitCounter 는 사이트 목록의 방문 요약을 구한다. *stats.Service 가 구현한다.
type VisitCounter interface {
	Visits(ctx context.Context, site model.Site) (stats.Visits, error)
}

// Admin 은 관리(admin) 그룹의 핸들러이다.
type Admin struct {
	sites          SiteAdmin
	visits         VisitCounter
	baseURL        string // 설치 코드에 넣는 서비스 주소. 비우면 요청의 주소
	trustForwarded bool
}

// NewAdmin 은 관리 핸들러를 만든다.
func NewAdmin(sites SiteAdmin, visits VisitCounter, baseURL string, trustForwarded bool) *Admin {
	return &Admin{sites: sites, visits: visits, baseURL: strings.TrimRight(baseURL, "/"), trustForwarded: trustForwarded}
}

type siteSummary struct {
	SiteID      string `json:"site_id"`
	Name        string `json:"name"`
	Domain      string `json:"domain"`
	TodayVisits int64  `json:"today_visits"`
	WeekVisits  int64  `json:"week_visits"`
	TotalVisits int64  `json:"total_visits"`
}

type siteDetail struct {
	SiteID           string    `json:"site_id"`
	SiteCode         string    `json:"site_code"`
	Name             string    `json:"name"`
	Domain           string    `json:"domain"`
	Timezone         string    `json:"timezone"`
	RetentionDays    int       `json:"retention_days"`
	CounterEnabled   bool      `json:"counter_enabled"`
	RestrictDomain   bool      `json:"restrict_domain"`
	ExcludeLocalhost bool      `json:"exclude_localhost"`
	ExcludedIPs      []string  `json:"excluded_ips"`
	CreatedAt        time.Time `json:"created_at"`
	InstallSnippet   string    `json:"install_snippet"`
}

type siteRequest struct {
	Name           *string `json:"name"`
	Domain         *string `json:"domain"`
	Timezone       *string `json:"timezone"`
	RetentionDays  *int    `json:"retention_days"`
	CounterEnabled *bool   `json:"counter_enabled"`

	RestrictDomain   *bool     `json:"restrict_domain"`
	ExcludeLocalhost *bool     `json:"exclude_localhost"`
	ExcludedIPs      *[]string `json:"excluded_ips"`
}

func (r siteRequest) input() admin.SiteInput {
	return admin.SiteInput{
		Name: r.Name, Domain: r.Domain, Timezone: r.Timezone,
		RetentionDays: r.RetentionDays, CounterEnabled: r.CounterEnabled,
		RestrictDomain: r.RestrictDomain, ExcludeLocalhost: r.ExcludeLocalhost, ExcludedIPs: r.ExcludedIPs,
	}
}

func (h *Admin) detail(r *http.Request, s model.Site) siteDetail {
	base := h.baseURL
	if base == "" {
		scheme := "http"
		if r.TLS != nil || h.trustForwarded {
			scheme = "https"
		}
		base = scheme + "://" + r.Host
	}
	ips := s.ExcludedIPs
	if ips == nil {
		ips = []string{}
	}
	return siteDetail{
		SiteID: s.SiteID, SiteCode: s.SiteCode, Name: s.Name, Domain: s.Domain, Timezone: s.Timezone,
		RetentionDays: s.RetentionDays, CounterEnabled: s.CounterEnabled, RestrictDomain: s.RestrictDomain,
		ExcludeLocalhost: s.ExcludeLocalhost, ExcludedIPs: ips, CreatedAt: s.CreatedAt.UTC(),
		InstallSnippet: `<script async src="` + base + `/count.js" data-site-code="` + s.SiteCode + `"></script>`,
	}
}

// ListSites 는 사이트 목록과 방문 요약을 돌려준다.
func (h *Admin) ListSites(c *echo.Context) error {
	ctx := c.Request().Context()
	sites, err := h.sites.Sites(ctx)
	if err != nil {
		return WriteError(c, err)
	}
	items := make([]siteSummary, 0, len(sites))
	for _, s := range sites {
		v, err := h.visits.Visits(ctx, s)
		if err != nil {
			return WriteError(c, err)
		}
		items = append(items, siteSummary{
			SiteID: s.SiteID, Name: s.Name, Domain: s.Domain,
			TodayVisits: v.Today, WeekVisits: v.Week, TotalVisits: v.Total,
		})
	}
	return c.JSON(http.StatusOK, map[string]any{"items": items})
}

// CreateSite 는 사이트를 등록한다.
func (h *Admin) CreateSite(c *echo.Context) error {
	var in siteRequest
	if err := readJSON(c, &in); err != nil {
		return WriteError(c, err)
	}
	site, err := h.sites.Create(c.Request().Context(), in.input())
	if err != nil {
		return WriteError(c, err)
	}
	return c.JSON(http.StatusCreated, h.detail(c.Request(), site))
}

// GetSite 는 사이트 설정과 설치 코드를 돌려준다.
func (h *Admin) GetSite(c *echo.Context) error {
	site, err := h.sites.Site(c.Request().Context(), c.Param("siteId"))
	if err != nil {
		return WriteError(c, err)
	}
	return c.JSON(http.StatusOK, h.detail(c.Request(), site))
}

// UpdateSite 는 지정한 설정만 바꾼다.
func (h *Admin) UpdateSite(c *echo.Context) error {
	var in siteRequest
	if err := readJSON(c, &in); err != nil {
		return WriteError(c, err)
	}
	site, err := h.sites.Update(c.Request().Context(), c.Param("siteId"), in.input())
	if err != nil {
		return WriteError(c, err)
	}
	return c.JSON(http.StatusOK, h.detail(c.Request(), site))
}

// DeleteSite 는 사이트와 통계를 지운다.
func (h *Admin) DeleteSite(c *echo.Context) error {
	if err := h.sites.Delete(c.Request().Context(), c.Param("siteId")); err != nil {
		return WriteError(c, err)
	}
	return c.NoContent(http.StatusNoContent)
}
