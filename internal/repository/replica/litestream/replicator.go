// Package litestream 은 Litestream 라이브러리로 만든 복제 구현이다. GCS 와 파일 복제본을 지원한다.
//
// 요청 밖에서 도는 작업은 만들지 않는다. 배경 동기화와 배경 정리를 끄고, 동기화와 정리를 호출할 때만 한다.
package litestream

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"

	ls "github.com/benbjohnson/litestream"
	_ "github.com/benbjohnson/litestream/file" // file:// 복제본
	_ "github.com/benbjohnson/litestream/gs"   // gs:// 복제본
	"github.com/superfly/ltx"

	"github.com/gtcheols/rcnd-licnt/internal/base/clock"
	"github.com/gtcheols/rcnd-licnt/internal/repository/replica"
)

// 기본값.
const (
	DefaultShutdownSyncTimeout = 3 * time.Second
	DefaultRetention           = 72 * time.Hour
	DefaultL0Retention         = 5 * time.Minute
	DefaultCompactInterval     = time.Hour
	DefaultSnapshotInterval    = 24 * time.Hour
)

// Options 는 Replicator 의 설정이다. 빈 값은 기본값을 쓴다.
type Options struct {
	// URL 은 복제본 위치이다. gs://bucket/path, file:///dir, 또는 디렉터리 경로.
	URL string
	// Client 는 복제 클라이언트이다. 비어 있으면 URL 로 만든다. (테스트에서 장애를 넣을 때 쓴다)
	Client ls.ReplicaClient
	// ShutdownSyncTimeout 은 종료할 때 마지막 동기화를 다시 시도하는 시간이다. 종료 마감 안으로 정한다.
	ShutdownSyncTimeout time.Duration
	// Retention 은 복제본의 과거 시점(스냅샷)을 보관하는 기간이다.
	Retention time.Duration
	// L0Retention 은 압축한 L0 파일을 남겨 두는 시간이다.
	L0Retention time.Duration
	// CompactInterval 은 압축 주기이다. 스냅샷이 필요한지도 이 주기로 확인한다.
	CompactInterval time.Duration
	// SnapshotInterval 은 새 스냅샷을 만드는 주기이다.
	SnapshotInterval time.Duration
	Clock            clock.Clock
}

func (o *Options) fill() {
	if o.ShutdownSyncTimeout <= 0 {
		o.ShutdownSyncTimeout = DefaultShutdownSyncTimeout
	}
	if o.Retention <= 0 {
		o.Retention = DefaultRetention
	}
	if o.L0Retention <= 0 {
		o.L0Retention = DefaultL0Retention
	}
	if o.CompactInterval <= 0 {
		o.CompactInterval = DefaultCompactInterval
	}
	if o.SnapshotInterval <= 0 {
		o.SnapshotInterval = DefaultSnapshotInterval
	}
	if o.Clock == nil {
		o.Clock = clock.System()
	}
}

var errBlocked = errors.New("litestream: replica writes are blocked")

// gate 는 복제본에 쓰기를 막을 수 있는 클라이언트이다. 작성 권한이 없는 DB 를 닫을 때 마지막 동기화가
// 오래된 내용을 올리지 못하게 한다.
type gate struct {
	ls.ReplicaClient
	blocked atomic.Bool
}

func (g *gate) WriteLTXFile(ctx context.Context, level int, lo, hi ltx.TXID, r io.Reader) (*ltx.FileInfo, error) {
	if g.blocked.Load() {
		return nil, errBlocked
	}
	return g.ReplicaClient.WriteLTXFile(ctx, level, lo, hi, r)
}

func (g *gate) DeleteLTXFiles(ctx context.Context, a []*ltx.FileInfo) error {
	if g.blocked.Load() {
		return errBlocked
	}
	return g.ReplicaClient.DeleteLTXFiles(ctx, a)
}

// Replicator 는 replica.Replicator 의 Litestream 구현이다.
type Replicator struct {
	opts   Options
	client *gate

	mu              sync.Mutex
	ldb             *ls.DB
	restored        ltx.TXID
	lastCompact     time.Time
	lastSnapshotChk time.Time
}

var _ replica.Replicator = (*Replicator)(nil)

// New 는 Replicator 를 만든다. 복제본에는 접근하지 않는다.
func New(opts Options) (*Replicator, error) {
	opts.fill()
	c := opts.Client
	if c == nil {
		var err error
		if c, err = ls.NewReplicaClientFromURL(opts.URL); err != nil {
			return nil, fmt.Errorf("litestream: replica url: %w", err)
		}
	}
	return &Replicator{opts: opts, client: &gate{ReplicaClient: c}}, nil
}

func (r *Replicator) replica(db *ls.DB) *ls.Replica { return ls.NewReplicaWithClient(db, r.client) }

// hasFiles 는 어느 레벨에든 파일이 하나라도 있는지 본다.
func (r *Replicator) hasFiles(ctx context.Context) (bool, error) {
	for level := 0; level <= ls.SnapshotLevel; level++ {
		it, err := r.client.LTXFiles(ctx, level, 0, false)
		if err != nil {
			return false, err
		}
		found := it.Next()
		err = errors.Join(it.Err(), it.Close())
		if err != nil {
			return false, err
		}
		if found {
			return true, nil
		}
	}
	return false, nil
}

func removeDBFiles(path string) error {
	for _, p := range []string{path, path + "-wal", path + "-shm"} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Restore 는 복제본에서 복원한다. "복제본 없음"은 복제본에 파일이 하나도 없는 경우로 한정한다.
// (앞쪽 파일이 사라진 복제본도 같은 오류를 내므로, 오류의 종류만으로 판단하면 기존 데이터를 빈 DB 로 덮는다)
func (r *Replicator) Restore(ctx context.Context, dbPath string) (replica.RestoreResult, error) {
	if err := removeDBFiles(dbPath); err != nil {
		return replica.RestoreResult{}, err
	}
	opt := ls.NewRestoreOptions()
	opt.OutputPath = dbPath
	txid, err := r.replica(nil).RestoreWithTXID(ctx, opt)

	r.mu.Lock()
	defer r.mu.Unlock()
	if err != nil {
		_ = removeDBFiles(dbPath)
		if errors.Is(err, ls.ErrTxNotAvailable) || errors.Is(err, ls.ErrNoSnapshots) {
			exist, e := r.hasFiles(ctx)
			if e != nil {
				return replica.RestoreResult{}, fmt.Errorf("litestream: list replica: %w", e)
			}
			if exist {
				return replica.RestoreResult{}, fmt.Errorf("litestream: replica has files but cannot be restored: %w", err)
			}
			r.restored = 0
			return replica.RestoreResult{}, nil
		}
		return replica.RestoreResult{}, fmt.Errorf("litestream: restore: %w", err)
	}
	r.restored = txid
	return replica.RestoreResult{Found: true, TXID: uint64(txid)}, nil
}

// Changed 는 복제본의 마지막 L0 위치가 복원한 위치와 다르면 참이다.
func (r *Replicator) Changed(ctx context.Context) (bool, error) {
	r.mu.Lock()
	restored := r.restored
	r.mu.Unlock()
	info, err := r.replica(nil).MaxLTXFileInfo(ctx, 0)
	if err != nil {
		return false, fmt.Errorf("litestream: latest position: %w", err)
	}
	return info.MaxTXID != restored, nil
}

// Start 는 복제 대상 DB 를 연결한다. 배경 동기화와 배경 업로드는 끈다.
func (r *Replicator) Start(ctx context.Context, dbPath string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ldb != nil {
		return errors.New("litestream: already started")
	}
	db := ls.NewDB(dbPath)
	db.MonitorInterval = 0
	db.ShutdownSyncTimeout = r.opts.ShutdownSyncTimeout
	db.L0Retention = r.opts.L0Retention
	rep := r.replica(db)
	rep.MonitorEnabled = false
	db.Replica = rep
	if err := r.client.Init(ctx); err != nil {
		return fmt.Errorf("litestream: init client: %w", err)
	}
	if err := db.Open(); err != nil {
		return fmt.Errorf("litestream: open: %w", err)
	}
	r.ldb = db
	r.lastCompact, r.lastSnapshotChk = time.Time{}, time.Time{}
	return nil
}

func (r *Replicator) db() (*ls.DB, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ldb == nil {
		return nil, errors.New("litestream: not started")
	}
	return r.ldb, nil
}

// Sync 는 복제가 끝날 때까지 기다린다.
func (r *Replicator) Sync(ctx context.Context) error {
	db, err := r.db()
	if err != nil {
		return err
	}
	if err := db.SyncAndWait(ctx); err != nil {
		return err
	}
	// 내가 올린 위치를 기억한다. (Changed 가 내 변경을 다른 인스턴스의 것으로 보지 않게 함)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.restored = db.Replica.Pos().TXID
	return nil
}

// Maintain 은 압축 주기가 되었으면 L1 로 압축하고, 스냅샷이 오래되었으면 새로 만들고 보관 기간이 지난 것을 정리한다.
// 첫 호출(인스턴스를 시작한 뒤)에도 확인한다. 인스턴스가 짧게 살아도 압축이 밀리지 않게 하기 위함이다.
func (r *Replicator) Maintain(ctx context.Context) error {
	db, err := r.db()
	if err != nil {
		return err
	}
	now := r.opts.Clock.Now()
	var errs []error

	r.mu.Lock()
	doCompact := r.lastCompact.IsZero() || now.Sub(r.lastCompact) >= r.opts.CompactInterval
	doSnapshot := r.lastSnapshotChk.IsZero() || now.Sub(r.lastSnapshotChk) >= r.opts.CompactInterval
	if doCompact {
		r.lastCompact = now
	}
	if doSnapshot {
		r.lastSnapshotChk = now
	}
	r.mu.Unlock()

	if doCompact {
		if _, err := db.Compact(ctx, 1); err != nil && !errors.Is(err, ls.ErrNoCompaction) {
			errs = append(errs, fmt.Errorf("compact: %w", err))
		}
	}
	if doSnapshot {
		errs = append(errs, r.snapshotIfDue(ctx, db, now))
	}
	return errors.Join(errs...)
}

func (r *Replicator) snapshotIfDue(ctx context.Context, db *ls.DB, now time.Time) error {
	info, err := r.replica(db).MaxLTXFileInfo(ctx, ls.SnapshotLevel)
	if err != nil {
		return fmt.Errorf("snapshot info: %w", err)
	}
	if info.MaxTXID != 0 && now.Sub(info.CreatedAt) < r.opts.SnapshotInterval {
		return nil
	}
	if _, err := db.Snapshot(ctx); err != nil {
		return fmt.Errorf("snapshot: %w", err)
	}
	st := ls.NewStore(nil, ls.CompactionLevels{{Level: 0}, {Level: 1, Interval: r.opts.CompactInterval}})
	st.SnapshotRetention = r.opts.Retention
	if err := st.EnforceSnapshotRetention(ctx, db); err != nil {
		return fmt.Errorf("snapshot retention: %w", err)
	}
	return nil
}

// Close 는 복제를 끝낸다. flush 가 거짓이면 복제본에 아무것도 쓰지 않고 닫는다.
func (r *Replicator) Close(ctx context.Context, flush bool) error {
	r.mu.Lock()
	db := r.ldb
	r.ldb = nil
	r.mu.Unlock()
	if db == nil {
		return nil
	}
	if !flush {
		r.client.blocked.Store(true)
		defer r.client.blocked.Store(false)
		db.ShutdownSyncTimeout = 0
		_ = db.Close(ctx)
		return nil
	}
	return db.Close(ctx)
}
