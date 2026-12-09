package hit

import (
	"context"
	"errors"
	"maps"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/rcnd-labs/rcnd-common/clocks"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store/sqlite"
)

// fakeRepo 는 임시 SQLite 에 반영하고, 정해 둔 오류를 순서대로 낸다.
type fakeRepo struct {
	mu     sync.Mutex
	db     *sqlite.Store
	errs   []error // Write 를 부를 때마다 하나씩 꺼내 낸다. nil 이면 성공
	writes int
	gone   string // 이 사이트는 삭제된 것처럼 보인다
}

type goneSite struct {
	store.Tx
	id string
}

func (g goneSite) GetSite(ctx context.Context, id string) (model.Site, error) {
	if id == g.id {
		return model.Site{}, model.ErrSiteNotFound
	}
	return g.Tx.GetSite(ctx, id)
}

func newFakeRepo(t *testing.T, sites ...model.Site) *fakeRepo {
	t.Helper()
	db, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	r := &fakeRepo{db: db}
	r.tx(t, func(ctx context.Context, tx store.Tx) error {
		for _, s := range sites {
			if err := tx.UpsertSite(ctx, s); err != nil {
				return err
			}
		}
		return nil
	})
	return r
}

func (r *fakeRepo) tx(t *testing.T, fn func(context.Context, store.Tx) error) {
	t.Helper()
	if _, err := r.db.RunTx(context.Background(), fn); err != nil {
		t.Fatal(err)
	}
}

func (r *fakeRepo) Read(ctx context.Context, fn func(context.Context, store.Reader) error) error {
	return fn(ctx, r.db.Reader())
}

func (r *fakeRepo) Write(ctx context.Context, fn func(context.Context, store.Tx) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.writes++
	var injected error
	if len(r.errs) > 0 {
		injected, r.errs = r.errs[0], r.errs[1:]
	}
	if injected != nil && model.CodeOf(injected) != model.CodeReplicationFailed {
		return injected // 반영하지 않는다
	}
	if _, err := r.db.RunTx(ctx, func(ctx context.Context, tx store.Tx) error {
		return fn(ctx, goneSite{Tx: tx, id: r.gone})
	}); err != nil {
		return err
	}
	return injected // nil 이거나 REPLICATION_FAILED (반영은 했다)
}

func (r *fakeRepo) total(t *testing.T, siteID, path string) model.Count {
	t.Helper()
	c, err := r.db.Reader().GetTotal(context.Background(), siteID, path)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// series 는 한 경로의 시간 단위 집계를 시각별로 돌려준다.
func (r *fakeRepo) series(t *testing.T, siteID, path string, event bool) map[int64]model.Count {
	t.Helper()
	rows, err := r.db.Reader().SelectSeries(context.Background(), model.Query{
		SiteID: siteID, Path: path, IsEvent: event, From: t0.AddDate(0, 0, -10), To: t0.AddDate(0, 0, 10),
	})
	if err != nil {
		t.Fatal(err)
	}
	out := map[int64]model.Count{}
	for _, row := range rows {
		out[row.Hour.Unix()] = row.Count
	}
	return out
}

var (
	t0   = time.Date(2026, 12, 6, 10, 30, 0, 0, time.UTC)
	site = model.Site{SiteID: "s1", SiteCode: "code1", Timezone: "UTC"}
)

const testUA = "Mozilla/5.0 (Windows NT 10.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36"

func hitReq(code, path string, event bool) model.HitReq {
	return model.HitReq{SiteCode: code, Path: path, Event: event, UserAgent: testUA, IP: "192.0.2.1"}
}

func newRec(t *testing.T, repo *fakeRepo, mod func(*Options)) (*Recorder, *clocks.FakeClock) {
	t.Helper()
	clk := clocks.NewFakeClock(t0)
	opts := Options{Clock: clk, FlushInterval: time.Minute, FlushMaxHits: 100, BufferMaxHits: 1000}
	if mod != nil {
		mod(&opts)
	}
	return New(repo, opts), clk
}

func rec(t *testing.T, h *Recorder, path string, event bool) {
	t.Helper()
	if err := h.Record(context.Background(), hitReq("code1", path, event)); err != nil {
		t.Fatal(err)
	}
}

func hour(tm time.Time) int64 { return tm.UTC().Truncate(time.Hour).Unix() }

func TestRecordValidation(t *testing.T) {
	h, _ := newRec(t, newFakeRepo(t, site), nil)
	ctx := context.Background()
	if err := h.Record(ctx, model.HitReq{Path: "/a"}); model.CodeOf(err) != model.CodeBadRequest {
		t.Fatalf("사이트 코드 없음: %v", err)
	}
	if err := h.Record(ctx, model.HitReq{SiteCode: "code1"}); model.CodeOf(err) != model.CodeBadRequest {
		t.Fatalf("경로 없음: %v", err)
	}
	if err := h.Record(ctx, model.HitReq{SiteCode: "none", Path: "/a"}); !errors.Is(err, model.ErrSiteNotFound) {
		t.Fatalf("없는 사이트: %v", err)
	}
}

func TestAggregation(t *testing.T) {
	repo := newFakeRepo(t, site)
	h, clk := newRec(t, repo, nil)
	rec(t, h, "/a/?x=1", false)
	rec(t, h, "/a", false)
	rec(t, h, "/b", false)
	rec(t, h, "signup", true)
	clk.Advance(time.Hour) // 다음 시간
	rec(t, h, "/a", false)
	if err := h.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}

	h0, h1 := hour(t0), hour(t0.Add(time.Hour))
	for _, want := range []struct {
		path  string
		event bool
		hours map[int64]model.Count
	}{
		{"/a", false, map[int64]model.Count{h0: {Views: 2, Visits: 1}, h1: {Views: 1}}},
		{"/b", false, map[int64]model.Count{h0: {Views: 1, Visits: 1}}},
		{"", false, map[int64]model.Count{h0: {Views: 3, Visits: 1}, h1: {Views: 1}}}, // 사이트 전체는 이벤트를 포함하지 않는다
		{"signup", true, map[int64]model.Count{h0: {Views: 1, Visits: 1}}},
	} {
		if got := repo.series(t, "s1", want.path, want.event); !maps.Equal(got, want.hours) {
			t.Errorf("%q = %+v, want %+v", want.path, got, want.hours)
		}
	}
	if got := repo.total(t, "s1", "/a"); got != (model.Count{Views: 3, Visits: 1}) {
		t.Errorf("/a 누적 = %+v", got)
	}
	if got := repo.total(t, "s1", ""); got != (model.Count{Views: 4, Visits: 1}) {
		t.Errorf("사이트 누적 = %+v (이벤트 제외)", got)
	}
	if got := repo.total(t, "s1", "signup"); got.Views != 0 {
		t.Error("이벤트가 누적 카운터에 들어갔다")
	}
}

func TestFlushConditions(t *testing.T) {
	repo := newFakeRepo(t, site)
	h, clk := newRec(t, repo, func(o *Options) { o.FlushMaxHits = 5 })
	for range 3 {
		rec(t, h, "/a", false)
	}
	if repo.writes != 0 {
		t.Fatalf("조건 전에 플러시했다 (%d 번)", repo.writes)
	}
	if st := h.Status(); st.Buffered != 3 {
		t.Fatalf("버퍼 = %d, want 3", st.Buffered)
	}
	clk.Advance(61 * time.Second) // 간격이 지났다
	rec(t, h, "/a", false)
	if repo.writes != 1 || h.Status().Buffered != 0 {
		t.Fatalf("간격 뒤 플러시: writes=%d buffered=%d", repo.writes, h.Status().Buffered)
	}
	for range 5 { // 버퍼가 가득 차면 간격 전에도 플러시한다
		rec(t, h, "/a", false)
	}
	if repo.writes != 2 {
		t.Fatalf("건수 조건 플러시: writes=%d, want 2", repo.writes)
	}
	if repo.total(t, "s1", "").Views != 9 {
		t.Fatalf("합계 = %d, want 9", repo.total(t, "s1", "").Views)
	}
	if h.Status().LastFlushAt.IsZero() || !h.Status().FlushOK {
		t.Fatalf("상태 = %+v", h.Status())
	}
}

func TestEmptyBufferDoesNotWrite(t *testing.T) {
	repo := newFakeRepo(t, site)
	h, _ := newRec(t, repo, nil)
	if err := h.Flush(context.Background()); err != nil || repo.writes != 0 {
		t.Fatalf("빈 버퍼: err=%v writes=%d", err, repo.writes)
	}
}

// 작성 권한이 없으면 버퍼에 남겼다가 권한을 얻은 뒤 한 번만 반영한다.
func TestNotWriterKeepsBuffer(t *testing.T) {
	repo := newFakeRepo(t, site)
	repo.errs = []error{model.ErrNotWriter, model.ErrNotWriter}
	h, _ := newRec(t, repo, nil)
	for range 4 {
		rec(t, h, "/a", false)
	}
	for range 2 {
		if err := h.Flush(context.Background()); !errors.Is(err, model.ErrNotWriter) {
			t.Fatalf("Flush = %v, want NOT_WRITER", err)
		}
	}
	if st := h.Status(); st.Buffered != 4 || st.FlushOK {
		t.Fatalf("실패 뒤 상태 = %+v", st)
	}
	if repo.total(t, "s1", "").Views != 0 {
		t.Fatal("반영하지 못했는데 집계가 있다")
	}
	rec(t, h, "/a", false)
	if err := h.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := repo.total(t, "s1", "").Views; got != 5 {
		t.Fatalf("합계 = %d, want 5 (실패한 4 건과 새 1 건이 한 번씩)", got)
	}
}

// 복제에 실패해도 DB 에는 반영했으므로 다시 더하지 않는다. 복제만 다시 시도한다.
func TestReplicationFailureDoesNotDoubleCount(t *testing.T) {
	repo := newFakeRepo(t, site)
	repo.errs = []error{model.NewError(model.CodeReplicationFailed, "x", nil)}
	h, _ := newRec(t, repo, nil)
	for range 3 {
		rec(t, h, "/a", false)
	}
	if err := h.Flush(context.Background()); model.CodeOf(err) != model.CodeReplicationFailed {
		t.Fatalf("Flush = %v", err)
	}
	if h.Status().Buffered != 0 {
		t.Fatal("반영한 히트가 버퍼에 남았다")
	}
	writes := repo.writes
	if err := h.Flush(context.Background()); err != nil { // 버퍼는 비었지만 복제를 다시 시도한다
		t.Fatal(err)
	}
	if repo.writes != writes+1 {
		t.Fatalf("복제 재시도를 위해 Write 를 부르지 않았다 (writes=%d)", repo.writes)
	}
	if got := repo.total(t, "s1", "").Views; got != 3 {
		t.Fatalf("합계 = %d, want 3", got)
	}
	writes = repo.writes
	_ = h.Flush(context.Background()) // 복제에 성공했으면 더 부르지 않는다
	if repo.writes != writes {
		t.Fatal("복제가 끝났는데 Write 를 불렀다")
	}
}

func TestBufferLimitDropsNewHits(t *testing.T) {
	repo := newFakeRepo(t, site)
	repo.errs = []error{model.ErrNotWriter}
	h, _ := newRec(t, repo, func(o *Options) { o.BufferMaxHits = 3; o.FlushMaxHits = 1000 })
	for range 5 {
		rec(t, h, "/a", false)
	}
	if st := h.Status(); st.Buffered != 3 || st.Dropped != 2 {
		t.Fatalf("상태 = %+v, want 버퍼 3 버림 2", st)
	}
}

func TestCloseFlushesAndDropsWhenNotWriter(t *testing.T) {
	repo := newFakeRepo(t, site)
	h, _ := newRec(t, repo, nil)
	rec(t, h, "/a", false)
	if err := h.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if repo.total(t, "s1", "").Views != 1 {
		t.Fatal("종료할 때 마지막 플러시를 하지 않았다")
	}

	repo2 := newFakeRepo(t, site)
	for range closeAttempts {
		repo2.errs = append(repo2.errs, model.ErrNotWriter)
	}
	h2, _ := newRec(t, repo2, nil)
	rec(t, h2, "/a", false)
	rec(t, h2, "/b", false)
	if err := h2.Close(context.Background()); !errors.Is(err, model.ErrNotWriter) {
		t.Fatalf("Close = %v", err)
	}
	if st := h2.Status(); st.Dropped != 2 || st.Buffered != 0 {
		t.Fatalf("권한 없이 종료: %+v, want 버린 2", st)
	}
}

// 다른 인스턴스가 잠깐 쓰는 중이면 다시 시도해 반영한다.
func TestCloseRetriesWhileNotWriter(t *testing.T) {
	repo := newFakeRepo(t, site)
	repo.errs = []error{model.ErrNotWriter, model.ErrNotWriter}
	h, _ := newRec(t, repo, nil)
	rec(t, h, "/a", false)
	if err := h.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st := h.Status(); st.Dropped != 0 || repo.total(t, "s1", "").Views != 1 {
		t.Fatalf("다시 시도해 반영해야 한다: %+v", st)
	}
}

func TestDeletedSiteIsNotApplied(t *testing.T) {
	repo := newFakeRepo(t, site, model.Site{SiteID: "s2", SiteCode: "code2", Timezone: "UTC"})
	h, _ := newRec(t, repo, nil)
	rec(t, h, "/a", false)
	if err := h.Record(context.Background(), hitReq("code2", "/b", false)); err != nil {
		t.Fatal(err)
	}
	repo.gone = "s2" // 플러시 전에 사이트가 삭제됐다
	if err := h.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if repo.total(t, "s2", "").Views != 0 {
		t.Fatal("삭제된 사이트의 집계가 반영됨")
	}
	if repo.total(t, "s1", "").Views != 1 {
		t.Fatal("남은 사이트의 집계가 사라졌다")
	}
}

// 여러 요청이 동시에 와도 세는 값이 맞는다. (go test -race)
func TestConcurrentRecord(t *testing.T) {
	repo := newFakeRepo(t, site)
	h, _ := newRec(t, repo, func(o *Options) { o.FlushMaxHits = 50 })
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			for range 100 {
				if err := h.Record(context.Background(), hitReq("code1", "/a", false)); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
	if err := h.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := repo.total(t, "s1", "").Views; got != 2000 {
		t.Fatalf("합계 = %d, want 2000", got)
	}
}
