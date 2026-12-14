// Package repository 는 업무 로직이 데이터에 접근하는 유일한 입구이다.
// 읽기, 쓰기 직렬화, 작성 권한, 복원, 복제 확정을 맡는다. SQL 과 업무 규칙은 담지 않는다.
package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/rcnd-labs/rcnd-common/clocks"
	"github.com/rcnd-labs/rcnd-common/logs"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/replica"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

// 로그 속성 이름.
const (
	LogKeyTXID   = "txid"
	LogKeyFound  = "found"
	LogKeyMillis = "ms"
	LogKeyError  = "error"
	LogKeyFails  = "fails"
)

const (
	// maintainTimeout 은 압축·스냅샷의 마감이다. 수집 요청 안에서 돌므로 짧게 둔다.
	maintainTimeout = 5 * time.Second
	// maintainFailLimit 번 이어서 실패하면 오류로 기록한다. (복제본이 압축되지 않으면 복원이 느려진다)
	maintainFailLimit = 3
	releaseTimeout    = 3 * time.Second
)

// Config 는 Repository 의 설정이다.
type Config struct {
	// DBPath 는 로컬 DB 파일 경로이다. 복제본이 원본이며 이 파일은 복원한 사본이다.
	DBPath string
}

// Deps 는 runner 가 고른 구현이다.
type Deps struct {
	OpenStore func(ctx context.Context, path string) (store.Store, error)
	Replica   replica.Replicator
	Lease     replica.Lease
	Clock     clocks.Clock
}

// Repository 는 DB 와 복제본, 작성 권한을 하나로 묶는다.
type Repository struct {
	cfg  Config
	deps Deps

	swapMu  sync.RWMutex // 읽기는 공유, 저장소를 바꾸는 동안은 독점
	writeMu sync.Mutex   // 쓰기, 작성 권한, 복원을 직렬화한다
	st      store.Store

	dirty         bool // DB 에 반영했으나 아직 복제하지 못한 변경이 있음 (writeMu 로 보호)
	maintainFails int  // 이어서 실패한 압축·스냅샷 횟수 (writeMu 로 보호)

	statMu    sync.Mutex
	replOK    bool
	lastRepl  time.Time
	closed    bool
	lastError error
}

// Open 은 복제본에서 복원하고 DB 를 열고 복제를 시작한다. 작성 권한은 쓸 때만 얻는다.
// 복제본에 파일이 있는데 복원하지 못하면 오류를 돌려준다. (빈 DB 로 시작해 기존 데이터를 덮지 않기 위함)
func Open(ctx context.Context, cfg Config, deps Deps) (*Repository, error) {
	if deps.Clock == nil {
		deps.Clock = clocks.SystemClock()
	}
	if err := os.MkdirAll(filepath.Dir(cfg.DBPath), 0o755); err != nil {
		return nil, fmt.Errorf("repository: create db dir: %w", err)
	}
	r := &Repository{cfg: cfg, deps: deps, replOK: true}
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	if err := r.reopenLocked(ctx); err != nil {
		return nil, err
	}
	return r, nil
}

// reopenLocked 는 저장소를 닫고(복제본에는 쓰지 않는다) 복제본에서 다시 복원해 연다. writeMu 를 잡고 부른다.
func (r *Repository) reopenLocked(ctx context.Context) error {
	r.swapMu.Lock()
	defer r.swapMu.Unlock()
	r.closeStoreLocked(ctx, false)

	from := r.deps.Clock.Now()
	res, err := r.deps.Replica.Restore(ctx, r.cfg.DBPath)
	if err != nil {
		return fmt.Errorf("repository: restore: %w", err)
	}
	logs.InfoContext(ctx, "restored", LogKeyFound, res.Found, LogKeyTXID, res.TXID,
		LogKeyMillis, r.deps.Clock.Now().Sub(from).Milliseconds())

	st, err := r.deps.OpenStore(ctx, r.cfg.DBPath)
	if err != nil {
		return fmt.Errorf("repository: open store: %w", err)
	}
	if err := r.deps.Replica.Start(ctx, r.cfg.DBPath); err != nil {
		_ = st.Close()
		return fmt.Errorf("repository: start replica: %w", err)
	}
	r.st = st
	r.dirty = false
	return nil
}

// closeStoreLocked 는 복제를 끝내고 저장소를 닫는다. swapMu 를 독점으로 잡고 부른다.
// 복제를 먼저 끝낸다. (복제가 읽는 WAL 이 저장소를 닫을 때 사라지지 않게 함)
func (r *Repository) closeStoreLocked(ctx context.Context, flush bool) error {
	if r.st == nil {
		return nil
	}
	err := r.deps.Replica.Close(ctx, flush)
	err = errors.Join(err, r.st.Close())
	r.st = nil
	return err
}

// tryWriterLocked 는 작성 권한을 얻거나 갱신한다. 권한이 있으면 true 이다. writeMu 를 잡고 부른다.
func (r *Repository) tryWriterLocked(ctx context.Context) (bool, error) {
	if r.st == nil {
		if err := r.reopenLocked(ctx); err != nil {
			return false, err
		}
	}
	if r.deps.Lease.Held() {
		err := r.deps.Lease.Renew(ctx)
		if err == nil {
			return true, nil
		}
		if errors.Is(err, replica.ErrLost) {
			// 그 사이 다른 인스턴스가 가져갔다. 올리지 않고 닫은 뒤 최신 복제본으로 다시 연다.
			logs.WarnContext(ctx, "writer lease lost")
			return false, r.reopenLocked(ctx)
		}
		return false, err
	}
	ok, err := r.deps.Lease.Acquire(ctx)
	if err != nil || !ok {
		return false, err
	}
	changed, err := r.deps.Replica.Changed(ctx)
	if err != nil {
		return false, err
	}
	if changed {
		// 복원한 뒤 다른 인스턴스가 올렸다. 뒤처진 DB 를 올리면 그 변경이 사라지므로 다시 복원한다.
		logs.InfoContext(ctx, "replica changed since restore, restoring again")
		if err := r.reopenLocked(ctx); err != nil {
			return false, err
		}
	}
	return true, nil
}

func notWriter(cause error) error {
	if cause == nil {
		return model.ErrNotWriter
	}
	return model.NewError(model.CodeNotWriter, "not the writer", cause)
}

func storeUnavailable(cause error) error {
	return model.NewError(model.CodeStoreUnavailable, "store unavailable", cause)
}

// Read 는 읽기 전용으로 접근한다. 작성 권한이 없어도 동작하며, 저장소를 바꾸는 동안에는 기다린다.
func (r *Repository) Read(ctx context.Context, fn func(ctx context.Context, rd store.Reader) error) error {
	r.swapMu.RLock()
	defer r.swapMu.RUnlock()
	if r.st == nil {
		return storeUnavailable(nil)
	}
	return fn(ctx, r.st.Reader())
}

// Write 는 작성 권한 획득 → 트랜잭션 → 복제 완료 → 권한 반납의 순서로 쓴다. 쓰기는 하나씩 실행한다.
// 쓰지 않는 동안 권한을 쥐지 않는다. (트래픽이 끊긴 채 남은 인스턴스가 다른 인스턴스를 막지 않게 함)
// 복제하지 못한 변경이 있으면 권한을 계속 가진다.
//
// 오류는 반영 여부로 구분한다. NOT_WRITER 와 fn 이 돌려준 오류는 반영하지 않은 것이고,
// REPLICATION_FAILED 는 로컬 DB 에는 반영했으나 복제하지 못한 것이다. (이후 쓰기에서 복제를 다시 시도한다)
// fn 이 바꾼 것이 없고 복제할 것도 없으면 복제하지 않는다. (복원한 인스턴스의 첫 동기화는 DB 전체를 올린다)
func (r *Repository) Write(ctx context.Context, fn func(ctx context.Context, tx store.Tx) error) error {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	if r.isClosed() {
		return storeUnavailable(errors.New("closed"))
	}

	ok, err := r.tryWriterLocked(ctx)
	if err != nil {
		return notWriter(err)
	}
	if !ok {
		return notWriter(nil)
	}
	defer r.releaseIfCleanLocked(ctx)

	changed, err := r.st.RunTx(ctx, fn)
	if err != nil {
		return err
	}
	if changed {
		r.dirty = true
	}
	if !r.dirty {
		return nil
	}

	// 권한이 남은 시간 안에 복제를 끝낸다. (넘기면 다른 인스턴스가 이어받아 쓸 수 있다)
	syncCtx, cancel := context.WithTimeout(ctx, max(r.deps.Lease.Remaining(), time.Millisecond))
	defer cancel()
	syncFrom := r.deps.Clock.Now()
	if err := r.deps.Replica.Sync(syncCtx); err != nil {
		r.setReplication(false, err)
		logs.ErrorContext(ctx, "replication failed", LogKeyError, err.Error())
		return model.NewError(model.CodeReplicationFailed, "replication failed", err)
	}
	r.dirty = false
	r.setReplication(true, nil)
	logs.InfoContext(ctx, "replica synced", LogKeyMillis, r.deps.Clock.Now().Sub(syncFrom).Milliseconds())

	mctx, mcancel := context.WithTimeout(context.WithoutCancel(ctx), maintainTimeout)
	defer mcancel()
	if err := r.deps.Replica.Maintain(mctx); err != nil {
		r.maintainFails++
		log := logs.WarnContext
		if r.maintainFails >= maintainFailLimit {
			log = logs.ErrorContext
		}
		log(ctx, "replica maintenance failed", LogKeyError, err.Error(), LogKeyFails, r.maintainFails)
	} else {
		r.maintainFails = 0
	}
	return nil
}

// releaseIfCleanLocked 는 복제할 것이 남지 않았으면 작성 권한을 반납한다. 실패하면 TTL 이 지나 풀린다.
func (r *Repository) releaseIfCleanLocked(ctx context.Context) {
	if r.dirty || !r.deps.Lease.Held() {
		return
	}
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseTimeout)
	defer cancel()
	if err := r.deps.Lease.Release(rctx); err != nil {
		logs.WarnContext(ctx, "writer lease release failed", LogKeyError, err.Error())
	}
}

func (r *Repository) setReplication(ok bool, err error) {
	r.statMu.Lock()
	defer r.statMu.Unlock()
	r.replOK, r.lastError = ok, err
	if ok {
		r.lastRepl = r.deps.Clock.Now()
	}
}

func (r *Repository) isClosed() bool {
	r.statMu.Lock()
	defer r.statMu.Unlock()
	return r.closed
}

// Ping 은 DB 에 접근할 수 있는지 확인한다. (복원이 끝나 열려 있어야 한다)
func (r *Repository) Ping(ctx context.Context) error {
	r.swapMu.RLock()
	defer r.swapMu.RUnlock()
	if r.st == nil {
		return storeUnavailable(nil)
	}
	return r.st.Ping(ctx)
}

// Status 는 데이터 계층의 상태이다.
func (r *Repository) Status() model.RepositoryStatus {
	r.statMu.Lock()
	st := model.RepositoryStatus{ReplicationOK: r.replOK, LastReplicationAt: r.lastRepl}
	r.statMu.Unlock()
	r.swapMu.RLock()
	st.Ready = r.st != nil
	r.swapMu.RUnlock()
	st.Writer = r.deps.Lease.Held()
	for _, suffix := range []string{"", "-wal"} {
		if fi, err := os.Stat(r.cfg.DBPath + suffix); err == nil {
			st.DBSizeBytes += fi.Size()
		}
	}
	return st
}

// Close 는 작성 권한이 있고 복제하지 못한 변경이 있으면 마지막 복제를 하고, 권한을 반납한 뒤 DB 를 닫는다.
// 권한이 없거나 복제할 것이 없으면 복제본에 아무것도 쓰지 않는다.
func (r *Repository) Close(ctx context.Context) error {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	r.statMu.Lock()
	already := r.closed
	r.closed = true
	r.statMu.Unlock()
	if already {
		return nil
	}

	r.swapMu.Lock()
	defer r.swapMu.Unlock()
	writer := r.deps.Lease.Held()
	// 복제하지 못한 변경이 있을 때만 마지막 복제를 한다. 권한 반납에 실패해 권한이 남아 있어도 바뀐 것이 없으면
	// 올리지 않는다. (Litestream 0.5.20 은 동기화한 적 없는 DB 를 닫을 때 DB 전체를 올린다)
	err := r.closeStoreLocked(ctx, writer && r.dirty)
	if writer {
		err = errors.Join(err, r.deps.Lease.Release(ctx))
	}
	return err
}
