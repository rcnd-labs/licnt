package hit

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/gtcheols/rcnd-common/clocks"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

// fakeRepo 는 메모리에 집계를 쌓고, 정해 둔 오류를 순서대로 낸다.
type fakeRepo struct {
	mu     sync.Mutex
	sites  map[string]model.Site // 코드로 찾는다
	pages  map[model.PageKey]model.Count
	totals map[model.TotalKey]model.Count
	errs   []error // Write 를 부를 때마다 하나씩 꺼내 낸다. nil 이면 성공
	writes int
	// replFailApplies : REPLICATION_FAILED 를 낼 때 집계는 반영한다 (실제 repository 와 같다)
}

func newFakeRepo(sites ...model.Site) *fakeRepo {
	r := &fakeRepo{sites: map[string]model.Site{}, pages: map[model.PageKey]model.Count{}, totals: map[model.TotalKey]model.Count{}}
	for _, s := range sites {
		r.sites[s.SiteCode] = s
	}
	return r
}

func (r *fakeRepo) Read(ctx context.Context, fn func(context.Context, store.Reader) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return fn(ctx, fakeTx{r})
}

func (r *fakeRepo) Write(ctx context.Context, fn func(context.Context, store.Tx) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.writes++
	var injected error
	if len(r.errs) > 0 {
		injected, r.errs = r.errs[0], r.errs[1:]
	}
	if model.CodeOf(injected) == model.CodeNotWriter || (injected != nil && model.CodeOf(injected) != model.CodeReplicationFailed) {
		return injected // 반영하지 않는다
	}
	if err := fn(ctx, fakeTx{r}); err != nil {
		return err
	}
	return injected // nil 이거나 REPLICATION_FAILED (반영은 했다)
}

type fakeTx struct{ r *fakeRepo }

func (t fakeTx) GetSite(_ context.Context, id string) (model.Site, error) {
	for _, s := range t.r.sites {
		if s.SiteID == id {
			return s, nil
		}
	}
	return model.Site{}, model.ErrSiteNotFound
}
func (t fakeTx) GetSiteByCode(_ context.Context, code string) (model.Site, error) {
	if s, ok := t.r.sites[code]; ok {
		return s, nil
	}
	return model.Site{}, model.ErrSiteNotFound
}
func (t fakeTx) SelectSites(context.Context) ([]model.Site, error)                  { return nil, nil }
func (t fakeTx) UpsertSite(context.Context, model.Site) error                       { return nil }
func (t fakeTx) SelectSeries(context.Context, model.Query) ([]model.HourRow, error) { return nil, nil }
func (t fakeTx) GetTotal(_ context.Context, id, p string) (model.Count, error) {
	return t.r.totals[model.TotalKey{SiteID: id, Path: p}], nil
}
func (t fakeTx) ApplyDelta(_ context.Context, d model.Delta) error {
	for k, c := range d.Pages {
		v := t.r.pages[k]
		v.Views += c.Views
		t.r.pages[k] = v
	}
	for k, c := range d.Totals {
		v := t.r.totals[k]
		v.Views += c.Views
		t.r.totals[k] = v
	}
	return nil
}

var (
	t0   = time.Date(2026, 12, 6, 10, 30, 0, 0, time.UTC)
	site = model.Site{SiteID: "s1", SiteCode: "code1"}
)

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
	if err := h.Record(context.Background(), model.HitReq{SiteCode: "code1", Path: path, Event: event}); err != nil {
		t.Fatal(err)
	}
}

func hour(tm time.Time) int64 { return tm.UTC().Truncate(time.Hour).Unix() }

func TestRecordValidation(t *testing.T) {
	h, _ := newRec(t, newFakeRepo(site), nil)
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
	repo := newFakeRepo(site)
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
	want := map[model.PageKey]int64{
		{SiteID: "s1", Path: "/a", Hour: h0}: 2, {SiteID: "s1", Path: "/b", Hour: h0}: 1,
		{SiteID: "s1", Path: "", Hour: h0}:                      3, // 사이트 전체는 이벤트를 포함하지 않는다
		{SiteID: "s1", Path: "signup", IsEvent: true, Hour: h0}: 1,
		{SiteID: "s1", Path: "/a", Hour: h1}:                    1, {SiteID: "s1", Path: "", Hour: h1}: 1,
	}
	if len(repo.pages) != len(want) {
		t.Fatalf("집계 행 수 = %d, want %d: %+v", len(repo.pages), len(want), repo.pages)
	}
	for k, v := range want {
		if repo.pages[k].Views != v {
			t.Errorf("%+v = %d, want %d", k, repo.pages[k].Views, v)
		}
	}
	if got := repo.totals[model.TotalKey{SiteID: "s1", Path: "/a"}].Views; got != 3 {
		t.Errorf("/a 누적 = %d, want 3", got)
	}
	if got := repo.totals[model.TotalKey{SiteID: "s1"}].Views; got != 4 {
		t.Errorf("사이트 누적 = %d, want 4 (이벤트 제외)", got)
	}
	if _, ok := repo.totals[model.TotalKey{SiteID: "s1", Path: "signup"}]; ok {
		t.Error("이벤트가 누적 카운터에 들어갔다")
	}
}

func TestFlushConditions(t *testing.T) {
	repo := newFakeRepo(site)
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
	if repo.totals[model.TotalKey{SiteID: "s1"}].Views != 9 {
		t.Fatalf("합계 = %d, want 9", repo.totals[model.TotalKey{SiteID: "s1"}].Views)
	}
	if h.Status().LastFlushAt.IsZero() || !h.Status().FlushOK {
		t.Fatalf("상태 = %+v", h.Status())
	}
}

func TestEmptyBufferDoesNotWrite(t *testing.T) {
	repo := newFakeRepo(site)
	h, _ := newRec(t, repo, nil)
	if err := h.Flush(context.Background()); err != nil || repo.writes != 0 {
		t.Fatalf("빈 버퍼: err=%v writes=%d", err, repo.writes)
	}
}

// 작성 권한이 없으면 버퍼에 남겼다가 권한을 얻은 뒤 한 번만 반영한다.
func TestNotWriterKeepsBuffer(t *testing.T) {
	repo := newFakeRepo(site)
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
	if len(repo.pages) != 0 {
		t.Fatal("반영하지 못했는데 집계가 있다")
	}
	rec(t, h, "/a", false)
	if err := h.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := repo.totals[model.TotalKey{SiteID: "s1"}].Views; got != 5 {
		t.Fatalf("합계 = %d, want 5 (실패한 4 건과 새 1 건이 한 번씩)", got)
	}
}

// 복제에 실패해도 DB 에는 반영했으므로 다시 더하지 않는다. 복제만 다시 시도한다.
func TestReplicationFailureDoesNotDoubleCount(t *testing.T) {
	repo := newFakeRepo(site)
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
	if got := repo.totals[model.TotalKey{SiteID: "s1"}].Views; got != 3 {
		t.Fatalf("합계 = %d, want 3", got)
	}
	writes = repo.writes
	_ = h.Flush(context.Background()) // 복제에 성공했으면 더 부르지 않는다
	if repo.writes != writes {
		t.Fatal("복제가 끝났는데 Write 를 불렀다")
	}
}

func TestBufferLimitDropsNewHits(t *testing.T) {
	repo := newFakeRepo(site)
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
	repo := newFakeRepo(site)
	h, _ := newRec(t, repo, nil)
	rec(t, h, "/a", false)
	if err := h.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if repo.totals[model.TotalKey{SiteID: "s1"}].Views != 1 {
		t.Fatal("종료할 때 마지막 플러시를 하지 않았다")
	}

	repo2 := newFakeRepo(site)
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
	repo := newFakeRepo(site)
	repo.errs = []error{model.ErrNotWriter, model.ErrNotWriter}
	h, _ := newRec(t, repo, nil)
	rec(t, h, "/a", false)
	if err := h.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st := h.Status(); st.Dropped != 0 || repo.totals[model.TotalKey{SiteID: "s1"}].Views != 1 {
		t.Fatalf("다시 시도해 반영해야 한다: %+v", st)
	}
}

func TestDeletedSiteIsNotApplied(t *testing.T) {
	repo := newFakeRepo(site, model.Site{SiteID: "s2", SiteCode: "code2"})
	h, _ := newRec(t, repo, nil)
	rec(t, h, "/a", false)
	if err := h.Record(context.Background(), model.HitReq{SiteCode: "code2", Path: "/b"}); err != nil {
		t.Fatal(err)
	}
	delete(repo.sites, "code2") // 플러시 전에 사이트가 삭제됐다
	if err := h.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	for k := range repo.pages {
		if k.SiteID == "s2" {
			t.Fatalf("삭제된 사이트의 집계가 반영됨: %+v", k)
		}
	}
	if repo.totals[model.TotalKey{SiteID: "s1"}].Views != 1 {
		t.Fatal("남은 사이트의 집계가 사라졌다")
	}
}

// 여러 요청이 동시에 와도 세는 값이 맞는다. (go test -race)
func TestConcurrentRecord(t *testing.T) {
	repo := newFakeRepo(site)
	h, _ := newRec(t, repo, func(o *Options) { o.FlushMaxHits = 50 })
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			for range 100 {
				if err := h.Record(context.Background(), model.HitReq{SiteCode: "code1", Path: "/a"}); err != nil {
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
	if got := repo.totals[model.TotalKey{SiteID: "s1"}].Views; got != 2000 {
		t.Fatalf("합계 = %d, want 2000", got)
	}
}
