// Package runner 는 licnt 서버의 생명주기(Prepare, Run, Finalize)를 맡고 의존성을 조립한다.
package runner

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/gtcheols/rcnd-common/apps"
	"github.com/gtcheols/rcnd-common/logs"

	"github.com/gtcheols/rcnd-licnt/internal/base/config"
	"github.com/gtcheols/rcnd-licnt/internal/server"
)

const readHeaderTimeout = 5 * time.Second

// Runner 는 한 번 실행하는 서버의 자원을 갖는다.
type Runner struct {
	conf    *config.ConfigVo
	handler http.Handler
	httpSrv *http.Server
	addr    net.Addr
}

// New 는 비어 있는 Runner 를 만든다.
func New() *Runner {
	return &Runner{}
}

// Prepare 는 설정을 읽고 의존성을 조립한다.
func (r *Runner) Prepare(_ context.Context, base *apps.BaseAppConf) error {
	conf, err := config.Load(base)
	if err != nil {
		return err
	}
	r.assemble(conf)
	return nil
}

func (r *Runner) assemble(conf *config.ConfigVo) {
	r.conf = conf
	r.handler = server.New()
}

// Run 은 HTTP 서버를 시작하고 반환한다. 포트를 열지 못하면 오류를 반환한다.
// 서버가 비정상으로 끝나면 apps.Stop 으로 앱을 멈춘다.
func (r *Runner) Run(ctx context.Context) error {
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", ":"+strconv.Itoa(r.conf.Port))
	if err != nil {
		return fmt.Errorf("runner: listen: %w", err)
	}
	r.addr = ln.Addr()

	// 서버 모드는 종료 시그널을 받으면 루트 컨텍스트를 먼저 취소한다.
	// 처리 중인 요청이 끊기지 않도록 값만 이어받고 취소는 떼어낸다.
	base := context.WithoutCancel(ctx)
	r.httpSrv = &http.Server{
		Handler:           r.handler,
		ReadHeaderTimeout: readHeaderTimeout,
		BaseContext:       func(net.Listener) context.Context { return base },
	}

	go func(srv *http.Server) {
		if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			logs.ErrorContext(base, "http server failed", "error", err.Error())
			apps.Stop(apps.ExitCodeFail)
		}
	}(r.httpSrv)

	logs.InfoContext(ctx, "http server started", "addr", r.addr.String())
	return nil
}

// Finalize 는 새 요청을 받지 않고 처리 중인 요청을 기다린 뒤 서버를 닫는다.
// Prepare 가 실패했거나 서버를 시작하지 않았으면 아무것도 하지 않는다.
func (r *Runner) Finalize(ctx context.Context) {
	if r.httpSrv == nil {
		return
	}
	if err := r.httpSrv.Shutdown(ctx); err != nil {
		logs.ErrorContext(ctx, "http server shutdown failed", "error", err.Error())
	}
}
