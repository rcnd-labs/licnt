// Package runner 는 licnt 서버의 생명주기(Prepare, Run, Finalize)를 맡고 의존성을 조립한다.
package runner

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/gtcheols/rcnd-common/apps"
	"github.com/gtcheols/rcnd-common/clocks"
	"github.com/gtcheols/rcnd-common/logs"

	"github.com/gtcheols/rcnd-licnt/frontend"
	"github.com/gtcheols/rcnd-licnt/internal/base/config"
	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository"
	"github.com/gtcheols/rcnd-licnt/internal/repository/replica"
	"github.com/gtcheols/rcnd-licnt/internal/repository/replica/litestream"
	"github.com/gtcheols/rcnd-licnt/internal/repository/replica/noop"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store/sqlite"
	"github.com/gtcheols/rcnd-licnt/internal/server"
	"github.com/gtcheols/rcnd-licnt/internal/service/hit"
)

const readHeaderTimeout = 5 * time.Second

// Runner 는 한 번 실행하는 서버의 자원을 갖는다.
type Runner struct {
	conf    *config.ConfigVo
	handler http.Handler
	httpSrv *http.Server
	addr    net.Addr

	repo *repository.Repository
	hits *hit.Recorder
}

// New 는 비어 있는 Runner 를 만든다.
func New() *Runner {
	return &Runner{}
}

// Prepare 는 설정을 읽고 의존성을 조립한다. 복제본에서 복원하고 DB 를 열기까지 마친다.
// 복제본에 데이터가 있는데 복원하지 못하면 오류를 반환해 시작하지 않는다. (빈 DB 로 시작해 덮어쓰지 않기 위함)
func (r *Runner) Prepare(ctx context.Context, base *apps.BaseAppConf) error {
	conf, err := config.Load(base)
	if err != nil {
		return err
	}
	r.conf = conf
	if err := r.assembleData(ctx); err != nil {
		return err
	}
	r.assemble(conf)
	return nil
}

// assembleData 는 복제 구현을 고르고 Repository 와 히트 서비스를 만든다.
func (r *Runner) assembleData(ctx context.Context) error {
	from := time.Now()
	defer func() { logs.InfoContext(ctx, "data assembled", "ms", time.Since(from).Milliseconds()) }()
	rep, lease, err := newReplica(r.conf)
	if err != nil {
		return err
	}
	r.repo, err = repository.Open(ctx, repository.Config{DBPath: r.conf.StorePath}, repository.Deps{
		OpenStore: func(ctx context.Context, path string) (store.Store, error) { return sqlite.Open(ctx, path) },
		Replica:   rep,
		Lease:     lease,
		Clock:     clocks.SystemClock(),
	})
	if err != nil {
		return fmt.Errorf("runner: open repository: %w", err)
	}
	r.hits = hit.New(r.repo, hit.Options{
		FlushInterval: r.conf.HitFlushInterval,
		FlushMaxHits:  r.conf.HitFlushMaxHits,
		BufferMaxHits: r.conf.HitBufferMaxHits,
		FlushTimeout:  r.conf.HitFlushTimeout,

		SessionTTL:      r.conf.SessionTTL,
		SaltRotation:    r.conf.SaltRotation,
		MaxPathsPerSite: r.conf.MaxPathsPerSite,
	})
	return ensureTestSite(ctx, r.conf, r.repo)
}

// newReplica 는 설정에 맞는 복제 구현과 작성 권한을 고른다. 복제본 URL 이 없으면 복제하지 않는다.
func newReplica(conf *config.ConfigVo) (replica.Replicator, replica.Lease, error) {
	if conf.ReplicaURL == "" {
		logs.Warn("replica url is empty, data is not replicated")
		return noop.Replicator{}, noop.Lease{}, nil
	}
	// 작성 권한 보유자는 apps 가 만든 인스턴스 ID 로 구분한다. 로그의 instance_id 와 같은 값이라 로그와 연결된다.
	if conf.InstanceID == "" {
		return nil, nil, errors.New("instance id is empty")
	}
	rep, err := litestream.New(litestream.Options{
		URL:                 conf.ReplicaURL,
		ShutdownSyncTimeout: conf.ReplicaShutdownSync,
		Retention:           conf.ReplicaRetention,
		CompactInterval:     conf.ReplicaCompactInterval,
		SnapshotInterval:    conf.ReplicaSnapshotInterval,
	})
	if err != nil {
		return nil, nil, err
	}
	lease, err := litestream.NewLease(conf.ReplicaURL, conf.InstanceID, conf.LeaseTTL, nil)
	if err != nil {
		return nil, nil, err
	}
	return rep, lease, nil
}

// ensureTestSite 는 시험 사이트 코드가 설정돼 있고 운영이 아니면 그 사이트를 만든다. 이미 있으면 건드리지 않는다.
// 작성 권한이 없으면(다른 인스턴스가 쓰는 중) 만들지 않고 넘어간다. 시작을 막지 않는다.
func ensureTestSite(ctx context.Context, conf *config.ConfigVo, repo *repository.Repository) error {
	if conf.TestSiteCode == "" || conf.IsProd() {
		return nil
	}
	err := repo.Read(ctx, func(ctx context.Context, rd store.Reader) error {
		_, err := rd.GetSiteByCode(ctx, conf.TestSiteCode)
		return err
	})
	if err == nil {
		return nil
	}
	if !errors.Is(err, model.ErrSiteNotFound) {
		return fmt.Errorf("runner: find test site: %w", err)
	}
	err = repo.Write(ctx, func(ctx context.Context, tx store.Tx) error {
		return tx.UpsertSite(ctx, model.Site{
			SiteID: "site-" + conf.TestSiteCode, SiteCode: conf.TestSiteCode, Name: conf.TestSiteName,
			Domain: conf.TestSiteDomain, Timezone: config.DefaultTestSiteTimeZone,
			CounterEnabled: true, CreatedAt: time.Now().UTC(),
		})
	})
	if errors.Is(err, model.ErrNotWriter) {
		logs.WarnContext(ctx, "test site not created, not the writer", "site_code", conf.TestSiteCode)
		return nil
	}
	if err != nil {
		return fmt.Errorf("runner: create test site: %w", err)
	}
	logs.InfoContext(ctx, "test site ready", "site_code", conf.TestSiteCode)
	return nil
}

func (r *Runner) assemble(conf *config.ConfigVo) {
	r.conf = conf
	deps := server.Deps{
		MaxBodyBytes:       conf.CollectMaxBodyBytes,
		TrustForwarded:     os.Getenv(envCloudRunService) != "",
		RateLimitPerMinute: conf.RateLimitPerMinute,
		Script:             frontend.CountScript(),
		ScriptMaxAge:       conf.ScriptMaxAge,
	}
	if r.hits != nil {
		deps.Collector = r.hits
	}
	if r.repo != nil {
		deps.Health = r.repo.Ping
	}
	if len(deps.Script) == 0 {
		logs.Warn("count.js is not built, /count.js returns 404 (make web)")
	}
	r.handler = server.New(deps)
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
// Prepare 가 실패했거나 서버를 시작하지 않았으면 만든 자원만 닫는다.
//
// 순서는 HTTP 서버 → 히트 서비스(마지막 플러시) → 저장소(마지막 복제, 작성 권한 반납)이다.
// 앞 단계가 실패해도 다음 단계는 실행한다.
func (r *Runner) Finalize(ctx context.Context) {
	if r.httpSrv != nil {
		if err := r.httpSrv.Shutdown(ctx); err != nil {
			logs.ErrorContext(ctx, "http server shutdown failed", "error", err.Error())
		}
	}
	if r.hits != nil {
		if err := r.hits.Close(ctx); err != nil {
			logs.ErrorContext(ctx, "hit service close failed", "error", err.Error())
		}
	}
	if r.repo != nil {
		if err := r.repo.Close(ctx); err != nil {
			logs.ErrorContext(ctx, "repository close failed", "error", err.Error())
		}
	}
}
