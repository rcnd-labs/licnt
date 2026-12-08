package runner

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/gtcheols/rcnd-licnt/internal/base/config"
)

func start(t *testing.T, ctx context.Context, handler http.Handler) (*Runner, string) {
	t.Helper()
	r := New()
	if err := r.assemble(&config.ConfigVo{}); err != nil { // Port 0 : 빈 포트
		t.Fatal(err)
	}
	if handler != nil {
		r.handler = handler
	}
	if err := r.Run(ctx); err != nil {
		t.Fatal(err)
	}
	return r, fmt.Sprintf("http://127.0.0.1:%d", r.addr.(*net.TCPAddr).Port)
}

func get(url string) (int, string, error) {
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 Chrome/140.0") // Go 의 기본값은 봇으로 걸러진다
	res, err := client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	return res.StatusCode, string(body), err
}

func TestServeAndShutdown(t *testing.T) {
	r, url := start(t, context.Background(), nil)

	status, _, err := get(url + "/health/check")
	if err != nil || status != http.StatusOK {
		t.Fatalf("status = %d, err = %v", status, err)
	}

	r.Finalize(context.Background())
	if _, _, err := get(url + "/health/check"); err == nil {
		t.Fatal("서버가 닫힌 뒤에도 응답합니다")
	}
}

// 종료 시그널은 루트 컨텍스트를 먼저 취소한다. 처리 중인 요청은 취소되지 않고 Finalize 가 기다려야 한다.
func TestRootCancelKeepsInFlightRequest(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		close(entered)
		<-release
		_, _ = fmt.Fprint(w, req.Context().Err())
	})
	ctx, cancel := context.WithCancel(context.Background())
	r, url := start(t, ctx, handler)

	result := make(chan string, 1)
	go func() {
		_, body, err := get(url)
		if err != nil {
			body = err.Error()
		}
		result <- body
	}()
	<-entered
	cancel()

	done := make(chan struct{})
	go func() {
		r.Finalize(context.Background())
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("처리 중인 요청을 기다리지 않았습니다")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	<-done

	if body := <-result; body != "<nil>" {
		t.Fatalf("요청 컨텍스트 = %q, 취소되지 않아야 합니다", body)
	}
}

func TestRunFailsWhenPortInUse(t *testing.T) {
	ln, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	r := New()
	if err := r.assemble(&config.ConfigVo{Port: ln.Addr().(*net.TCPAddr).Port}); err != nil {
		t.Fatal(err)
	}
	if err := r.Run(context.Background()); err == nil {
		r.Finalize(context.Background())
		t.Fatal("want listen error")
	}
}

func TestFinalizeWithoutRun(t *testing.T) {
	New().Finalize(context.Background())
}
