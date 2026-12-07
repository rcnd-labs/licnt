package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

// DefaultMaxBodyBytes 는 수집 요청 본문의 기본 상한이다.
const DefaultMaxBodyBytes = 4096

// Collector 는 수집 요청의 히트를 받는다. *hit.Recorder 가 구현한다.
type Collector interface {
	Record(ctx context.Context, in model.HitReq) error
}

// Collect 는 수집(collect) 그룹의 핸들러이다. (`/count`)
type Collect struct {
	collector Collector
	maxBody   int64
}

// NewCollect 는 수집 핸들러를 만든다. maxBody 가 0 이하이면 기본 상한을 쓴다.
func NewCollect(collector Collector, maxBody int64) *Collect {
	if maxBody <= 0 {
		maxBody = DefaultMaxBodyBytes
	}
	return &Collect{collector: collector, maxBody: maxBody}
}

// 1x1 투명 GIF. 이미지 픽셀(GET)의 응답이다.
var pixel = []byte{
	0x47, 0x49, 0x46, 0x38, 0x39, 0x61, 0x01, 0x00, 0x01, 0x00, 0x80, 0x00, 0x00, 0x00, 0x00, 0x00,
	0xff, 0xff, 0xff, 0x21, 0xf9, 0x04, 0x01, 0x00, 0x00, 0x00, 0x00, 0x2c, 0x00, 0x00, 0x00, 0x00,
	0x01, 0x00, 0x01, 0x00, 0x00, 0x02, 0x02, 0x44, 0x01, 0x00, 0x3b,
}

// hitBody 는 POST 본문이다. Content-Type 이 text/plain 이어도 JSON 으로 읽는다.
// (CORS 사전 요청을 피하고 sendBeacon 을 쓰기 위함)
type hitBody struct {
	SiteCode string `json:"site_code"`
	Path     string `json:"path"`
	Event    bool   `json:"event"`
}

// setCORS 는 수집 응답을 어느 출처의 브라우저에서도 받을 수 있게 한다.
func (h *Collect) setCORS(c *echo.Context) {
	c.Response().Header().Set("Access-Control-Allow-Origin", "*")
}

// CountPreflight 는 application/json 으로 보내는 호출의 사전 요청에 응답한다.
func (h *Collect) CountPreflight(c *echo.Context) error {
	h.setCORS(c)
	hd := c.Response().Header()
	hd.Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	hd.Set("Access-Control-Allow-Headers", "Content-Type")
	hd.Set("Access-Control-Max-Age", "86400")
	return c.NoContent(http.StatusNoContent)
}

// parseHitReq 는 요청에서 히트를 뽑는다. 본문은 Content-Type 과 관계없이 JSON 으로 읽어야 해서
// Echo 의 Bind 는 쓰지 않는다. (Bind 는 Content-Type 으로 형식을 고른다)
func (h *Collect) parseHitReq(w http.ResponseWriter, r *http.Request) (model.HitReq, error) {
	if r.Method == http.MethodGet {
		q := r.URL.Query()
		ev, _ := strconv.ParseBool(q.Get("event"))
		return model.HitReq{SiteCode: q.Get("site_code"), Path: q.Get("path"), Event: ev}, nil
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, h.maxBody))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return model.HitReq{}, model.NewError(model.CodePayloadTooLarge, "payload too large", err)
		}
		return model.HitReq{}, model.NewError(model.CodeBadRequest, "cannot read body", err)
	}
	var b hitBody
	if err := json.Unmarshal(body, &b); err != nil {
		return model.HitReq{}, model.NewError(model.CodeBadRequest, "invalid json", err)
	}
	return model.HitReq{SiteCode: b.SiteCode, Path: b.Path, Event: b.Event}, nil
}

// CountHit 은 히트 수집(CountHit)에 응답한다. 오류는 본문 없이 상태 코드로만 알린다.
// 수집 응답은 방문자의 페이지 표시를 막지 않아야 하므로 캐시하지 않고 빨리 끝낸다.
func (h *Collect) CountHit(c *echo.Context) error {
	h.setCORS(c)
	c.Response().Header().Set("Cache-Control", "no-store")
	r := c.Request()
	in, err := h.parseHitReq(c.Response(), r)
	if err == nil {
		err = h.collector.Record(r.Context(), in)
	}
	if err != nil {
		return c.NoContent(StatusOf(err))
	}
	if r.Method == http.MethodGet {
		return c.Blob(http.StatusOK, "image/gif", pixel)
	}
	return c.NoContent(http.StatusNoContent)
}
