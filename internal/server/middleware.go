package server

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/http"
	"sync/atomic"

	"github.com/gtcheols/rcnd-common/ctxs"
	"github.com/gtcheols/rcnd-common/logs"

	"github.com/gtcheols/rcnd-licnt/internal/base/clock"
)

// chain 은 요청 ID → 패닉 복구 → 접근 로그 순으로 감싼다.
// 접근 로그에는 방문자 IP 와 쿼리 문자열을 남기지 않는다. (경로와 상태, 걸린 시간만)
func chain(next http.Handler, clk clock.Clock) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := newRequestID()
		ctx := ctxs.WithRequestID(r.Context(), id)
		r = r.WithContext(ctx)
		w.Header().Set("X-Request-ID", id)

		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		start := clk.Now()
		defer func() {
			if rec := recover(); rec != nil {
				logs.ErrorContext(ctx, "panic in handler", "error", fmt.Sprint(rec))
				if !sw.wrote {
					sw.WriteHeader(http.StatusInternalServerError)
				}
			}
			logs.InfoContext(ctx, "access", "method", r.Method, "path", r.URL.Path,
				"status", sw.status, "ms", clk.Now().Sub(start).Milliseconds())
		}()
		next.ServeHTTP(sw, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.wrote {
		w.status, w.wrote = code, true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	w.wrote = true
	return w.ResponseWriter.Write(b)
}

var fallbackSeq atomic.Uint64

// newRequestID 는 16 자리 16진수 요청 ID 를 만든다. 난수를 얻지 못하면 순번을 쓴다.
func newRequestID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		binary.BigEndian.PutUint64(b[:], fallbackSeq.Add(1))
	}
	return hex.EncodeToString(b[:])
}
