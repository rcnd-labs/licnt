package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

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

func setCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
}

// countPreflight 는 application/json 으로 보내는 호출의 사전 요청에 응답한다.
func (h *handlers) countPreflight(w http.ResponseWriter, _ *http.Request) {
	setCORS(w)
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.Header().Set("Access-Control-Max-Age", "86400")
	w.WriteHeader(http.StatusNoContent)
}

func parseHit(w http.ResponseWriter, r *http.Request, maxBody int64) (model.HitInput, error) {
	if r.Method == http.MethodGet {
		q := r.URL.Query()
		ev, _ := strconv.ParseBool(q.Get("event"))
		return model.HitInput{SiteCode: q.Get("site_code"), Path: q.Get("path"), Event: ev}, nil
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return model.HitInput{}, model.NewError(model.CodePayloadTooLarge, "payload too large", err)
		}
		return model.HitInput{}, model.NewError(model.CodeBadRequest, "cannot read body", err)
	}
	var b hitBody
	if err := json.Unmarshal(body, &b); err != nil {
		return model.HitInput{}, model.NewError(model.CodeBadRequest, "invalid json", err)
	}
	return model.HitInput{SiteCode: b.SiteCode, Path: b.Path, Event: b.Event}, nil
}

// countHit 은 히트 수집(CountHit)에 응답한다. 오류는 본문 없이 상태 코드로만 알린다.
// 수집 응답은 방문자의 페이지 표시를 막지 않아야 하므로 캐시하지 않고 빨리 끝낸다.
func (h *handlers) countHit(w http.ResponseWriter, r *http.Request) {
	setCORS(w)
	w.Header().Set("Cache-Control", "no-store")
	in, err := parseHit(w, r, h.maxBody)
	if err == nil {
		err = h.collector.Record(r.Context(), in)
	}
	if err != nil {
		w.WriteHeader(statusOf(err))
		return
	}
	if r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "image/gif")
		_, _ = w.Write(pixel)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
