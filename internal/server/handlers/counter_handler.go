package handlers

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/service/stats"
)

// CounterQuery 는 카운터 조회이다. *stats.Service 가 구현한다.
type CounterQuery interface {
	CounterSite(ctx context.Context, code string) (model.Site, error)
	Counter(ctx context.Context, site model.Site, path string) (stats.Counter, error)
}

// Counter 는 카운터(counter) 그룹의 핸들러이다. (`/counter`)
type Counter struct {
	counter CounterQuery
	maxAge  time.Duration
}

// NewCounter 는 카운터 핸들러를 만든다. maxAge 는 응답의 캐시 허용 시간이다.
func NewCounter(q CounterQuery, maxAge time.Duration) *Counter {
	return &Counter{counter: q, maxAge: maxAge}
}

// allowOrigin 은 사이트의 도메인에서 온 브라우저 호출만 응답을 읽을 수 있게 한다.
func (h *Counter) allowOrigin(c *echo.Context, domain string) {
	origin := c.Request().Header.Get("Origin")
	u, err := url.Parse(origin)
	if err != nil || origin == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return
	}
	if strings.EqualFold(u.Host, domain) || strings.EqualFold(u.Hostname(), domain) {
		c.Response().Header().Set("Access-Control-Allow-Origin", origin)
	}
}

// GetCounter 는 오늘과 누적의 페이지뷰·방문 수를 돌려준다. 히트를 기록하지 않는다.
func (h *Counter) GetCounter(c *echo.Context) error {
	c.Response().Header().Set("Vary", "Origin") // 출처마다 헤더가 달라 캐시를 나눈다
	ctx := c.Request().Context()
	q := c.Request().URL.Query()
	site, err := h.counter.CounterSite(ctx, q.Get("site_code"))
	if err != nil {
		return WriteError(c, err)
	}
	h.allowOrigin(c, site.Domain)
	n, err := h.counter.Counter(ctx, site, q.Get("path"))
	if err != nil {
		return WriteError(c, err)
	}
	c.Response().Header().Set("Cache-Control", "public, max-age="+strconv.Itoa(int(h.maxAge.Seconds())))
	return c.JSON(http.StatusOK, map[string]any{"today": toCount(n.Today), "total": toCount(n.Total)})
}
