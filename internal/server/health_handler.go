package server

import "net/http"

// checkHealth 는 상태 확인(CheckHealth)에 응답한다. 복원이 끝나고 DB 에 접근할 수 있어야 정상이다.
// 응답에는 내부 정보(경로, 오류 원문)를 넣지 않는다.
func (h *handlers) checkHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if h.health != nil {
		if err := h.health(r.Context()); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"status":"unavailable"}` + "\n"))
			return
		}
	}
	_, _ = w.Write([]byte(`{"status":"ok"}` + "\n"))
}
