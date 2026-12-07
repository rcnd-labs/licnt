package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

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

func setCORS(c *echo.Context) {
	c.Response().Header().Set("Access-Control-Allow-Origin", "*")
}

// CountPreflight 는 application/json 으로 보내는 호출의 사전 요청에 응답한다.
func (h *Handlers) CountPreflight(c *echo.Context) error {
	setCORS(c)
	hd := c.Response().Header()
	hd.Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	hd.Set("Access-Control-Allow-Headers", "Content-Type")
	hd.Set("Access-Control-Max-Age", "86400")
	return c.NoContent(http.StatusNoContent)
}

// parseHitReq 는 요청에서 히트를 뽑는다. 본문은 Content-Type 과 관계없이 JSON 으로 읽어야 해서
// Echo 의 Bind 는 쓰지 않는다. (Bind 는 Content-Type 으로 형식을 고른다)
func parseHitReq(w http.ResponseWriter, r *http.Request, maxBody int64) (model.HitReq, error) {
	if r.Method == http.MethodGet {
		q := r.URL.Query()
		ev, _ := strconv.ParseBool(q.Get("event"))
		return model.HitReq{SiteCode: q.Get("site_code"), Path: q.Get("path"), Event: ev}, nil
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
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
func (h *Handlers) CountHit(c *echo.Context) error {
	setCORS(c)
	c.Response().Header().Set("Cache-Control", "no-store")
	r := c.Request()
	in, err := parseHitReq(c.Response(), r, h.maxBody)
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
