package handlers

import (
	"net"
	"net/http"
	"strings"
)

// ClientIP 는 방문자의 IP 를 정한다.
//
// trustForwarded 가 참(Cloud Run)이면 X-Forwarded-For 의 마지막 값을 쓴다. Cloud Run 이 덧붙인 값이며
// 그 앞의 값과 X-Real-IP 는 방문자가 넣을 수 있어 쓰지 않는다. 거짓이면 연결의 주소를 쓴다.
func ClientIP(r *http.Request, trustForwarded bool) string {
	if trustForwarded {
		if all := r.Header.Values("X-Forwarded-For"); len(all) > 0 {
			last := all[len(all)-1]
			if i := strings.LastIndexByte(last, ','); i >= 0 {
				last = last[i+1:]
			}
			if ip := strings.TrimSpace(last); ip != "" {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// isPrefetch 는 사용자가 아직 보지 않는 미리 읽기·미리 렌더링 요청이면 참이다.
func isPrefetch(h http.Header) bool {
	for _, name := range []string{"Sec-Purpose", "Purpose", "X-Purpose", "X-Moz"} {
		v := strings.ToLower(h.Get(name))
		if strings.Contains(v, "prefetch") || strings.Contains(v, "prerender") || strings.Contains(v, "preview") {
			return true
		}
	}
	return false
}
