package repository

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/replica"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

// calls 는 가짜들이 부른 순서를 기록한다.
type calls struct {
	mu  sync.Mutex
	log []string
}

func (c *calls) add(s string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.log = append(c.log, s)
}

func (c *calls) take() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := slices.Clone(c.log)
	c.log = nil
	return out
}

type fakeRep struct {
	c          *calls
	restoreErr error
	changed    bool
	syncErr    error
}

func (f *fakeRep) Restore(context.Context, string) (replica.RestoreResult, error) {
	f.c.add("restore")
	return replica.RestoreResult{Found: true}, f.restoreErr
}
func (f *fakeRep) Changed(context.Context) (bool, error) { f.c.add("changed"); return f.changed, nil }
func (f *fakeRep) Start(context.Context, string) error   { f.c.add("start"); return nil }
func (f *fakeRep) Sync(context.Context) error            { f.c.add("sync"); return f.syncErr }
func (f *fakeRep) Maintain(context.Context) error        { f.c.add("maintain"); return nil }
func (f *fakeRep) Close(_ context.Context, flush bool) error {
	if flush {
		f.c.add("replica-close-flush")
	} else {
		f.c.add("replica-close-discard")
	}
	return nil
}

type fakeLease struct {
	c         *calls
	held      bool
	grant     bool
	renewErr  error
	remaining time.Duration // 0 이면 1분
}

func (f *fakeLease) Acquire(context.Context) (bool, error) {
	f.c.add("acquire")
	if f.grant {
		f.held = true
	}
	return f.grant, nil
}
func (f *fakeLease) Renew(context.Context) error {
	f.c.add("renew")
	if f.renewErr != nil {
		f.held = false
	}
	return f.renewErr
}
func (f *fakeLease) Held() bool { return f.held }
func (f *fakeLease) Remaining() time.Duration {
	if f.remaining > 0 {
		return f.remaining
	}
	return time.Minute
}
func (f *fakeLease) Release(context.Context) error { f.c.add("release"); f.held = false; return nil }

// fakeStore 는 트랜잭션이 바꾼 것으로 보고할 값을 정한다.
type fakeStore struct {
	c       *calls
	changed bool
	txErr   error
}

func (f *fakeStore) Reader() store.Reader { return nil }
func (f *fakeStore) RunTx(ctx context.Context, fn func(context.Context, store.Tx) error) (bool, error) {
	f.c.add("tx")
	if err := fn(ctx, nil); err != nil {
		return false, err
	}
	return f.changed, f.txErr
}
func (f *fakeStore) Ping(context.Context) error { return nil }
func (f *fakeStore) Close() error               { f.c.add("store-close"); return nil }

type env struct {
	c     *calls
	rep   *fakeRep
	lease *fakeLease
	st    *fakeStore
	repo  *Repository
}

func newEnv(t *testing.T, grant bool) *env {
	t.Helper()
	c := &calls{}
	e := &env{c: c, rep: &fakeRep{c: c}, lease: &fakeLease{c: c, grant: grant}, st: &fakeStore{c: c, changed: true}}
	repo, err := Open(context.Background(), Config{DBPath: filepath.Join(t.TempDir(), "d", "licnt.db")}, Deps{
		OpenStore: func(context.Context, string) (store.Store, error) { c.add("open-store"); return e.st, nil },
		Replica:   e.rep,
		Lease:     e.lease,
	})
	if err != nil {
		t.Fatal(err)
	}
	e.repo = repo
	c.take()
	return e
}

func noop(context.Context, store.Tx) error { return nil }

func (e *env) write(fn func(context.Context, store.Tx) error) error {
	return e.repo.Write(context.Background(), fn)
}

func eq(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("호출 순서 = %v\nwant       %v", got, want)
	}
}

func TestOpenOrder(t *testing.T) {
	c := &calls{}
	rep, lease, st := &fakeRep{c: c}, &fakeLease{c: c, grant: true}, &fakeStore{c: c}
	_, err := Open(context.Background(), Config{DBPath: filepath.Join(t.TempDir(), "licnt.db")}, Deps{
		OpenStore: func(context.Context, string) (store.Store, error) { c.add("open-store"); return st, nil },
		Replica:   rep, Lease: lease,
	})
	if err != nil {
		t.Fatal(err)
	}
	// 복원 → DB 열기 → 복제 시작 → 작성 권한 시도 → (얻었으니) 복제본이 바뀌었는지 확인
	eq(t, c.take(), []string{"restore", "open-store", "start", "acquire", "changed"})
}

func TestOpenFailsWhenRestoreFails(t *testing.T) {
	c := &calls{}
	rep := &fakeRep{c: c, restoreErr: errors.New("복원할 수 없음")}
	_, err := Open(context.Background(), Config{DBPath: filepath.Join(t.TempDir(), "licnt.db")}, Deps{
		OpenStore: func(context.Context, string) (store.Store, error) {
			t.Fatal("복원에 실패했는데 DB 를 열었다")
			return nil, nil
		},
		Replica: rep, Lease: &fakeLease{c: c},
	})
	if err == nil {
		t.Fatal("복원에 실패했는데 열렸다")
	}
}

func TestWriteOrder(t *testing.T) {
	e := newEnv(t, true)
	if err := e.write(noop); err != nil {
		t.Fatal(err)
	}
	// 이미 권한이 있으면 갱신 → 트랜잭션 → 복제 → 정리
	eq(t, e.c.take(), []string{"renew", "tx", "sync", "maintain"})
}

func TestWriteWithoutChangeDoesNotSync(t *testing.T) {
	e := newEnv(t, true)
	e.st.changed = false
	if err := e.write(noop); err != nil {
		t.Fatal(err)
	}
	eq(t, e.c.take(), []string{"renew", "tx"})
}

func TestNotWriter(t *testing.T) {
	e := newEnv(t, false)
	called := false
	err := e.write(func(context.Context, store.Tx) error { called = true; return nil })
	if !errors.Is(err, model.ErrNotWriter) || called {
		t.Fatalf("err = %v, called = %v, want NOT_WRITER 이고 트랜잭션 없음", err, called)
	}
	eq(t, e.c.take(), []string{"acquire"})
	if e.repo.Status().Writer {
		t.Fatal("권한이 없는데 Writer 로 보고")
	}
	if err := e.repo.Read(context.Background(), func(context.Context, store.Reader) error { return nil }); err != nil {
		t.Fatalf("권한이 없어도 읽을 수 있어야 한다: %v", err)
	}
}

func TestFnErrorIsNotReplicated(t *testing.T) {
	e := newEnv(t, true)
	boom := errors.New("boom")
	if err := e.write(func(context.Context, store.Tx) error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	eq(t, e.c.take(), []string{"renew", "tx"})
}

// 복제에 실패하면 REPLICATION_FAILED 이다. 이후 쓰기는 바꾼 것이 없어도 복제를 다시 시도한다.
func TestReplicationFailureThenRetry(t *testing.T) {
	e := newEnv(t, true)
	e.rep.syncErr = errors.New("gcs down")
	err := e.write(noop)
	if model.CodeOf(err) != model.CodeReplicationFailed {
		t.Fatalf("err = %v, want REPLICATION_FAILED", err)
	}
	if e.repo.Status().ReplicationOK {
		t.Fatal("복제에 실패했는데 ReplicationOK")
	}
	e.c.take()

	e.rep.syncErr = nil
	e.st.changed = false // 이번에는 바꾼 것이 없다
	if err := e.write(noop); err != nil {
		t.Fatal(err)
	}
	eq(t, e.c.take(), []string{"renew", "tx", "sync", "maintain"})
	if !e.repo.Status().ReplicationOK {
		t.Fatal("복제에 성공했는데 ReplicationOK 가 아니다")
	}
}

// 권한을 얻은 뒤 복제본이 바뀌었으면 복원부터 다시 한다.
func TestReplicaChangedAfterAcquire(t *testing.T) {
	e := newEnv(t, true)
	e.lease.held = false // 이전에 권한이 없었다
	e.rep.changed = true
	if err := e.write(noop); err != nil {
		t.Fatal(err)
	}
	eq(t, e.c.take(), []string{
		"acquire", "changed",
		"replica-close-discard", "store-close", "restore", "open-store", "start", // 올리지 않고 닫은 뒤 다시 복원
		"tx", "sync", "maintain",
	})
}

// 권한을 잃으면 올리지 않고 닫은 뒤 다시 복원하고, 쓰기는 NOT_WRITER 이다.
func TestLeaseLost(t *testing.T) {
	e := newEnv(t, true)
	e.lease.renewErr = replica.ErrLost
	err := e.write(noop)
	if !errors.Is(err, model.ErrNotWriter) {
		t.Fatalf("err = %v, want NOT_WRITER", err)
	}
	eq(t, e.c.take(), []string{"renew", "replica-close-discard", "store-close", "restore", "open-store", "start"})
	if e.repo.Status().Writer {
		t.Fatal("권한을 잃었는데 Writer")
	}
}

func TestCloseAsWriterFlushesAndReleases(t *testing.T) {
	e := newEnv(t, true)
	if err := e.repo.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	eq(t, e.c.take(), []string{"replica-close-flush", "store-close", "release"})
	if err := e.write(noop); model.CodeOf(err) != model.CodeStoreUnavailable {
		t.Fatalf("닫은 뒤 쓰기 = %v, want STORE_UNAVAILABLE", err)
	}
	if err := e.repo.Close(context.Background()); err != nil {
		t.Fatalf("두 번 닫아도 오류가 아니어야 한다: %v", err)
	}
}

func TestCloseWithoutLeaseWritesNothing(t *testing.T) {
	e := newEnv(t, false)
	if err := e.repo.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	eq(t, e.c.take(), []string{"replica-close-discard", "store-close"})
}

// 갱신은 GCS 쓰기 작업이므로 남은 시간이 기준 이하일 때만 한다.
func TestRenewOnlyWhenLeaseIsRunningOut(t *testing.T) {
	c := &calls{}
	e := &env{c: c, rep: &fakeRep{c: c}, lease: &fakeLease{c: c, grant: true}, st: &fakeStore{c: c, changed: true}}
	repo, err := Open(context.Background(), Config{DBPath: filepath.Join(t.TempDir(), "d", "licnt.db"), RenewBelow: 30 * time.Second}, Deps{
		OpenStore: func(context.Context, string) (store.Store, error) { return e.st, nil },
		Replica:   e.rep,
		Lease:     e.lease,
	})
	if err != nil {
		t.Fatal(err)
	}
	e.repo = repo
	c.take()

	count := func(name string) int {
		n := 0
		for _, s := range c.take() {
			if s == name {
				n++
			}
		}
		return n
	}

	e.lease.remaining = time.Minute // 충분히 남았다
	for range 3 {
		if err := e.write(noop); err != nil {
			t.Fatal(err)
		}
	}
	if n := count("renew"); n != 0 {
		t.Fatalf("충분히 남았는데 %d 번 갱신했다", n)
	}

	e.lease.remaining = 20 * time.Second // 기준 이하
	if err := e.write(noop); err != nil {
		t.Fatal(err)
	}
	if n := count("renew"); n != 1 {
		t.Fatalf("기준 이하에서 갱신 횟수 = %d, want 1", n)
	}
}
