package server

import "net/http"

// checkHealth 는 상태 확인(CheckHealth)에 응답한다. 응답에는 내부 정보를 넣지 않는다.
func checkHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(`{"status":"ok"}` + "\n"))
}
