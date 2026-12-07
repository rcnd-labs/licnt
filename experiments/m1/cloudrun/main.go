// Cloud Run 시험 서버. 요청 기반 과금에서 Litestream 복제와 작성 권한 임대가 어떻게 동작하는지 측정한다.
// 실험 코드이며 제품 코드로 옮기지 않는다.
package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"cloud.google.com/go/storage"
	"github.com/benbjohnson/litestream"
	"github.com/benbjohnson/litestream/gs"
	"github.com/superfly/ltx"
	_ "modernc.org/sqlite"

	"github.com/gtcheols/rcnd-licnt/experiments/m1/gcslease"
)

type counted struct {
	litestream.ReplicaClient
	list, get, put, del atomic.Int64
	putBytes            atomic.Int64
}

func (c *counted) LTXFiles(ctx context.Context, l int, s ltx.TXID, m bool) (ltx.FileIterator, error) {
	c.list.Add(1)
	return c.ReplicaClient.LTXFiles(ctx, l, s, m)
}
func (c *counted) OpenLTXFile(ctx context.Context, l int, lo, hi ltx.TXID, o, sz int64) (readCloser, error) {
	c.get.Add(1)
	return c.ReplicaClient.OpenLTXFile(ctx, l, lo, hi, o, sz)
}
func (c *counted) WriteLTXFile(ctx context.Context, l int, lo, hi ltx.TXID, r reader) (*ltx.FileInfo, error) {
	c.put.Add(1)
	i, err := c.ReplicaClient.WriteLTXFile(ctx, l, lo, hi, r)
	if err == nil {
		c.putBytes.Add(i.Size)
	}
	return i, err
}
func (c *counted) DeleteLTXFiles(ctx context.Context, a []*ltx.FileInfo) error {
	c.del.Add(1)
	return c.ReplicaClient.DeleteLTXFiles(ctx, a)
}
func (c *counted) take() map[string]int64 {
	return map[string]int64{"list": c.list.Swap(0), "get": c.get.Swap(0), "put": c.put.Swap(0), "delete": c.del.Swap(0), "put_bytes": c.putBytes.Swap(0)}
}

type server struct {
	id       string
	bucket   string
	prefix   string
	started  time.Time
	leaseTTL time.Duration

	cl     *storage.Client
	client *counted
	lease  *gcslease.Lease

	mu       sync.Mutex // 쓰기, 복원, 복제를 직렬화한다
	app      *sql.DB
	ldb      *litestream.DB
	dir      string
	restored ltx.TXID
	pending  int // 아직 DB 에 반영하지 않은 히트 (메모리 버퍼)
	dropped  int

	ticks    atomic.Int64 // 배경 고루틴이 CPU 를 받는지 보기 위한 틱
	maxGapMs atomic.Int64
}

func jl(msg string, kv ...any) { slog.Info(msg, kv...) }

func newClient(bucket, path string) *counted {
	g := gs.NewReplicaClient()
	g.Bucket, g.Path = bucket, path
	return &counted{ReplicaClient: g}
}

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	s := &server{id: fmt.Sprintf("%x", time.Now().UnixNano()&0xffffff), started: time.Now()}
	s.bucket, s.prefix = os.Getenv("BUCKET"), os.Getenv("PREFIX")
	s.leaseTTL = 30 * time.Second
	if d, err := time.ParseDuration(os.Getenv("LEASE_TTL")); err == nil {
		s.leaseTTL = d
	}
	jl("boot", "id", s.id, "bucket", s.bucket, "prefix", s.prefix, "lease_ttl", s.leaseTTL.String(), "revision", os.Getenv("K_REVISION"))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	go s.tick(ctx)

	var err error
	if s.cl, err = storage.NewClient(ctx); err != nil {
		jl("fatal", "err", err.Error())
		os.Exit(1)
	}
	s.client = newClient(s.bucket, s.prefix+"/db")
	s.lease = gcslease.New(s.cl.Bucket(s.bucket), s.prefix+"/lease", s.id, s.leaseTTL)
	t0 := time.Now()
	if err := s.open(ctx); err != nil {
		jl("fatal", "msg", "기동 중단", "err", err.Error())
		os.Exit(1)
	}
	jl("ready", "startup_ms", time.Since(t0).Milliseconds(), "ops", s.client.take(), "restored_txid", s.restored.String())

	mux := http.NewServeMux()
	mux.HandleFunc("/state", s.handle(s.state))
	mux.HandleFunc("/hit", s.handle(s.hit))
	mux.HandleFunc("/flush", s.handle(s.flush))
	mux.HandleFunc("/seed", s.handle(s.seed))
	mux.HandleFunc("/maintain", s.handle(s.maintain))
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	srv := &http.Server{Addr: ":" + port, Handler: mux, BaseContext: func(net_ listener) context.Context { return context.WithoutCancel(ctx) }}
	go func() {
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			jl("fatal", "err", err.Error())
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	s.terminate(srv)
}

// tick 은 요청 밖에서 CPU 가 주어지는지 본다. 1초마다 깨어나 간격이 얼마나 벌어졌는지 기록한다.
func (s *server) tick(ctx context.Context) {
	last := time.Now()
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			if gap := now.Sub(last).Milliseconds(); gap > s.maxGapMs.Load() {
				s.maxGapMs.Store(gap)
			}
			last = now
			s.ticks.Add(1)
		}
	}
}

func (s *server) terminate(srv *http.Server) {
	from := time.Now()
	jl("sigterm", "id", s.id, "pending", s.pending, "writer", s.lease.Held())
	sctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	_ = srv.Shutdown(sctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	var flushErr error
	if s.lease.Held() && s.ldb != nil {
		flushErr = s.flushLocked(sctx)
		if s.ldb != nil {
			if err := s.ldb.Close(sctx); err != nil && flushErr == nil {
				flushErr = err
			}
			_ = s.app.Close()
		}
		_ = s.lease.Release(sctx)
	} else {
		s.dropped += s.pending
		s.pending = 0
	}
	jl("terminated", "id", s.id, "total_ms", time.Since(from).Milliseconds(), "flush_err", fmt.Sprint(flushErr), "dropped", s.dropped, "ops", s.client.take())
	os.Exit(0)
}

func (s *server) handle(f func(ctx context.Context, r *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		from := time.Now()
		v, err := f(r.Context(), r)
		w.Header().Set("Content-Type", "application/json")
		out := map[string]any{"id": s.id, "path": r.URL.Path, "ms": time.Since(from).Milliseconds()}
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			out["error"] = err.Error()
		} else {
			out["result"] = v
		}
		_ = json.NewEncoder(w).Encode(out)
	}
}

// ---- 복원과 열기

func restoreTo(ctx context.Context, c litestream.ReplicaClient, path string) (txid ltx.TXID, found bool, err error) {
	opt := litestream.NewRestoreOptions()
	opt.OutputPath = path
	txid, err = litestream.NewReplicaWithClient(nil, c).RestoreWithTXID(ctx, opt)
	if err != nil {
		if errors.Is(err, litestream.ErrTxNotAvailable) || errors.Is(err, litestream.ErrNoSnapshots) {
			return 0, false, nil
		}
		return 0, false, err
	}
	return txid, true, nil
}

func (s *server) anyObject(ctx context.Context) (bool, error) {
	it := s.cl.Bucket(s.bucket).Objects(ctx, &storage.Query{Prefix: s.prefix + "/db/"})
	_, err := it.Next()
	if errors.Is(err, errIteratorDone) {
		return false, nil
	}
	return err == nil, err
}

// open 은 복원하고 DB 를 연다. 복제본에 파일이 있는데 복원하지 못하면 오류를 돌려 기동을 중단한다.
func (s *server) open(ctx context.Context) error {
	var err error
	if s.dir, err = os.MkdirTemp("", "licnt"); err != nil {
		return err
	}
	path := filepath.Join(s.dir, "licnt.db")
	t0 := time.Now()
	txid, found, err := restoreTo(ctx, s.client, path)
	if err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	if !found {
		if exist, err := s.anyObject(ctx); err != nil {
			return err
		} else if exist {
			return errors.New("복제본에 파일이 있으나 복원할 수 없음")
		}
	}
	s.restored = txid
	jl("restored", "found", found, "ms", time.Since(t0).Milliseconds(), "txid", txid.String(), "ops", s.client.take())

	if s.app, err = sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(wal)&_pragma=synchronous(normal)&_pragma=wal_autocheckpoint(0)"); err != nil {
		return err
	}
	if _, err = s.app.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS hit(id INTEGER PRIMARY KEY, body BLOB)`); err != nil {
		return err
	}
	s.ldb = litestream.NewDB(path)
	s.ldb.MonitorInterval = 0
	s.ldb.ShutdownSyncTimeout = 5 * time.Second
	rep := litestream.NewReplicaWithClient(s.ldb, s.client)
	rep.MonitorEnabled = false
	s.ldb.Replica = rep
	if err = s.client.Init(ctx); err != nil {
		return err
	}
	if err = s.ldb.Open(); err != nil {
		return err
	}
	_, err = s.ensureWriterLocked(ctx)
	return err
}

func (s *server) closeLocked(ctx context.Context) {
	if s.ldb != nil {
		_ = s.ldb.Close(ctx)
		_ = s.app.Close()
		s.ldb, s.app = nil, nil
	}
	_ = os.RemoveAll(s.dir)
}

func (s *server) latestL0(ctx context.Context) (ltx.TXID, error) {
	info, err := litestream.NewReplicaWithClient(litestream.NewDB(filepath.Join(os.TempDir(), "x.db")), s.client).MaxLTXFileInfo(ctx, 0)
	return info.MaxTXID, err
}

// ensureWriterLocked 는 작성 권한을 얻거나 갱신한다. 새로 얻었고 복원한 뒤 복제본이 바뀌었으면 다시 복원한다.
func (s *server) ensureWriterLocked(ctx context.Context) (bool, error) {
	if s.lease.Held() {
		err := s.lease.Renew(ctx)
		if err == nil {
			return true, nil
		}
		if errors.Is(err, gcslease.ErrLost) {
			s.dropped += s.pending
			jl("lease_lost", "id", s.id, "dropped", s.pending)
			s.pending = 0
			s.closeLocked(ctx) // 복제본에 쓰지 않는다. 다음에 다시 얻으면 새로 복원한다.
			return false, s.reopenReadOnlyLocked(ctx)
		}
		return false, err
	}
	ok, err := s.lease.Acquire(ctx)
	if err != nil || !ok {
		return false, err
	}
	last, err := s.latestL0(ctx)
	if err != nil {
		return false, err
	}
	if last != s.restored {
		jl("replica_changed", "restored", s.restored.String(), "latest", last.String())
		s.closeLocked(ctx)
		if err := s.reopenLocked(ctx); err != nil {
			return false, err
		}
	}
	return true, nil
}

func (s *server) reopenLocked(ctx context.Context) error {
	pending := s.pending
	err := s.open2(ctx)
	s.pending = pending
	return err
}
func (s *server) reopenReadOnlyLocked(ctx context.Context) error { return s.open2(ctx) }
func (s *server) open2(ctx context.Context) error {
	// open 이 ensureWriterLocked 를 다시 부르지 않도록 임대 확인 없이 복원·열기만 한다.
	var err error
	if s.dir, err = os.MkdirTemp("", "licnt"); err != nil {
		return err
	}
	path := filepath.Join(s.dir, "licnt.db")
	txid, found, err := restoreTo(ctx, s.client, path)
	if err != nil {
		return err
	}
	_ = found
	s.restored = txid
	if s.app, err = sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(wal)&_pragma=synchronous(normal)&_pragma=wal_autocheckpoint(0)"); err != nil {
		return err
	}
	if _, err = s.app.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS hit(id INTEGER PRIMARY KEY, body BLOB)`); err != nil {
		return err
	}
	s.ldb = litestream.NewDB(path)
	s.ldb.MonitorInterval = 0
	s.ldb.ShutdownSyncTimeout = 5 * time.Second
	rep := litestream.NewReplicaWithClient(s.ldb, s.client)
	rep.MonitorEnabled = false
	s.ldb.Replica = rep
	return s.ldb.Open()
}

// ---- 요청 처리

func (s *server) rows(ctx context.Context) int {
	var n int
	if s.app != nil {
		_ = s.app.QueryRowContext(ctx, `SELECT count(*) FROM hit`).Scan(&n)
	}
	return n
}

func (s *server) state(ctx context.Context, r *http.Request) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return map[string]any{
		"revision": os.Getenv("K_REVISION"), "uptime_s": int(time.Since(s.started).Seconds()),
		"writer": s.lease.Held(), "rows_in_db": s.rows(ctx), "pending": s.pending, "dropped": s.dropped,
		"restored_txid": s.restored.String(), "ticks": s.ticks.Load(), "max_tick_gap_ms": s.maxGapMs.Swap(0),
		"goroutines": goroutines(),
	}, nil
}

func (s *server) hit(ctx context.Context, r *http.Request) (any, error) {
	n, _ := strconv.Atoi(r.URL.Query().Get("n"))
	if n <= 0 {
		n = 1
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending += n
	return map[string]any{"pending": s.pending}, nil
}

func (s *server) apply(ctx context.Context, rows int) error {
	tx, err := s.app.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	b := make([]byte, 200)
	for range rows {
		_, _ = rand.Read(b)
		if _, err := tx.ExecContext(ctx, `INSERT INTO hit(body) VALUES(?)`, b); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// flushLocked : 권한 갱신 → 버퍼 반영 → 복제 완료 대기. 복제가 갱신 시점의 ttl 안에 끝나야 한다.
func (s *server) flushLocked(ctx context.Context) error {
	ok, err := s.ensureWriterLocked(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("NOT_WRITER")
	}
	if s.pending == 0 {
		return nil
	}
	sctx, cancel := context.WithTimeout(ctx, s.lease.Remaining())
	defer cancel()
	if err := s.apply(sctx, s.pending); err != nil {
		return err
	}
	s.pending = 0
	return s.ldb.SyncAndWait(sctx)
}

func (s *server) flush(ctx context.Context, r *http.Request) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.client.take()
	pending := s.pending
	t0 := time.Now()
	err := s.flushLocked(ctx)
	return map[string]any{"flushed": pending, "flush_ms": time.Since(t0).Milliseconds(), "ops": s.client.take(),
		"lease_ops": fmt.Sprintf("%+v", s.lease.Ops)}, err
}

func (s *server) seed(ctx context.Context, r *http.Request) (any, error) {
	mb, _ := strconv.Atoi(r.URL.Query().Get("mb"))
	s.mu.Lock()
	defer s.mu.Unlock()
	if ok, err := s.ensureWriterLocked(ctx); err != nil || !ok {
		return nil, errors.Join(errors.New("NOT_WRITER"), err)
	}
	t0 := time.Now()
	for range mb {
		b := make([]byte, 1000)
		tx, err := s.app.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		for range 1000 {
			_, _ = rand.Read(b)
			if _, err := tx.ExecContext(ctx, `INSERT INTO hit(body) VALUES(?)`, b); err != nil {
				return nil, err
			}
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
	}
	gen := time.Since(t0).Milliseconds()
	s.client.take()
	t1 := time.Now()
	err := s.ldb.SyncAndWait(ctx)
	return map[string]any{"seed_mb": mb, "generate_ms": gen, "sync_ms": time.Since(t1).Milliseconds(), "ops": s.client.take()}, err
}

func (s *server) maintain(ctx context.Context, r *http.Request) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ok, err := s.ensureWriterLocked(ctx); err != nil || !ok {
		return nil, errors.Join(errors.New("NOT_WRITER"), err)
	}
	s.client.take()
	t0 := time.Now()
	s.ldb.L0Retention = time.Nanosecond
	out := map[string]any{}
	if _, err := s.ldb.Compact(ctx, 1); err != nil {
		out["compact_err"] = err.Error()
	}
	out["compact_ms"] = time.Since(t0).Milliseconds()
	t1 := time.Now()
	if _, err := s.ldb.Snapshot(ctx); err != nil {
		out["snapshot_err"] = err.Error()
	}
	out["snapshot_ms"] = time.Since(t1).Milliseconds()
	out["ops"] = s.client.take()
	return out, nil
}
