package hit

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

// fakeArchive 는 올린 파일을 메모리에 둔다.
type fakeArchive struct {
	files map[string][]byte
	calls int
	err   error
}

func newFakeArchive() *fakeArchive { return &fakeArchive{files: map[string][]byte{}} }

func (a *fakeArchive) Put(_ context.Context, month, localPath string) (bool, error) {
	a.calls++
	if a.err != nil {
		return false, a.err
	}
	if _, ok := a.files[month]; ok {
		return false, nil
	}
	b, err := os.ReadFile(localPath)
	if err != nil {
		return false, err
	}
	a.files[month] = b
	return true, nil
}

func seoulAt(t *testing.T, month time.Month, day, hour int) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Seoul")
	if err != nil {
		t.Fatal(err)
	}
	return time.Date(2026, month, day, hour, 0, 0, 0, loc)
}

// 10월 3시각과 11월 1시각의 집계가 있는 저장소를 만든다.
func archiveRepo(t *testing.T) *fakeRepo {
	t.Helper()
	repo := newFakeRepo(t, model.Site{SiteID: "s1", SiteCode: "code1", Timezone: "Asia/Seoul", RetentionDays: 1000})
	repo.tx(t, func(ctx context.Context, tx store.Tx) error {
		d := model.Delta{Pages: map[model.PageKey]model.Count{}, Totals: map[model.TotalKey]model.Count{}, Dims: map[model.DimKey]model.Count{}}
		for _, h := range []time.Time{seoulAt(t, 10, 5, 0), seoulAt(t, 10, 5, 12), seoulAt(t, 10, 5, 23), seoulAt(t, 11, 8, 1)} {
			d.Pages[model.PageKey{SiteID: "s1", Path: "/p", Hour: h.Unix()}] = model.Count{Views: 2, Visits: 1}
		}
		return tx.ApplyDelta(ctx, d)
	})
	return repo
}

// pageRows 는 10월과 11월에 걸친 "/p" 의 시간 집계 행 수이다.
func pageRows(t *testing.T, repo *fakeRepo) int {
	t.Helper()
	rows, err := repo.db.Reader().SelectSeries(context.Background(), model.Query{
		SiteID: "s1", Path: "/p", From: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatal(err)
	}
	return len(rows)
}

func archived(t *testing.T, repo *fakeRepo) []string {
	t.Helper()
	got, err := repo.db.Reader().SelectArchives(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// 끝난 지 3일이 지난 달만, 이른 달부터 한 번에 한 달씩 보관한다.
func TestArchiveNextOneEndedMonthAtATime(t *testing.T) {
	repo := archiveRepo(t)
	arc := newFakeArchive()
	h, clk := newRec(t, repo, func(o *Options) { o.Archive = arc })
	ctx := context.Background()

	h.archiveNext(ctx) // t0 는 서울의 12-06 이므로 10월과 11월 모두 3일이 지났다
	if got := archived(t, repo); len(got) != 1 || got[0] != "2026-10" {
		t.Fatalf("보관 = %v", got)
	}
	h.archiveNext(ctx)
	if got := archived(t, repo); len(got) != 2 || got[1] != "2026-11" {
		t.Fatalf("보관 = %v", got)
	}
	if len(arc.files["2026-10"]) == 0 || len(arc.files["2026-11"]) == 0 {
		t.Fatalf("올린 파일 = %v", len(arc.files))
	}
	h.archiveNext(ctx) // 12월은 아직 끝나지 않았다
	if got := archived(t, repo); len(got) != 2 || arc.calls != 2 {
		t.Fatalf("보관 = %v, 올린 횟수 = %d", got, arc.calls)
	}
	_ = clk
}

// 끝난 지 3일이 지나지 않은 달은 보관하지 않는다.
func TestArchiveWaitsThreeDaysAfterMonthEnd(t *testing.T) {
	repo := archiveRepo(t)
	arc := newFakeArchive()
	h, clk := newRec(t, repo, func(o *Options) { o.Archive = arc })
	clk.Set(time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)) // 10월이 끝난 지 2일
	h.archiveNext(context.Background())
	if len(archived(t, repo)) != 0 || arc.calls != 0 {
		t.Fatal("3일이 지나기 전에 보관했다")
	}
	clk.Set(time.Date(2026, 11, 4, 0, 0, 0, 0, time.UTC))
	h.archiveNext(context.Background())
	if got := archived(t, repo); len(got) != 1 {
		t.Fatalf("보관 = %v", got)
	}
}

// 실패하면 기록하지 않고 1시간 뒤에 다시 시도한다.
func TestArchiveFailureRetriesAfterAnHour(t *testing.T) {
	repo := archiveRepo(t)
	arc := newFakeArchive()
	arc.err = errors.New("storage down")
	h, clk := newRec(t, repo, func(o *Options) { o.Archive = arc })
	ctx := context.Background()

	h.archiveNext(ctx)
	h.archiveNext(ctx) // 1시간 안이므로 시도하지 않는다
	if arc.calls != 1 || len(archived(t, repo)) != 0 {
		t.Fatalf("올린 횟수 = %d, 보관 = %v", arc.calls, archived(t, repo))
	}
	clk.Advance(time.Hour + time.Minute)
	arc.err = nil
	h.archiveNext(ctx)
	if got := archived(t, repo); len(got) != 1 || got[0] != "2026-10" {
		t.Fatalf("보관 = %v", got)
	}
}

// 이미 있는 파일은 덮어쓰지 않고 보관한 것으로 기록한다.
func TestArchiveKeepsExistingFile(t *testing.T) {
	repo := archiveRepo(t)
	arc := newFakeArchive()
	arc.files["2026-10"] = []byte("older")
	h, _ := newRec(t, repo, func(o *Options) { o.Archive = arc })
	h.archiveNext(context.Background())
	if string(arc.files["2026-10"]) != "older" {
		t.Error("기존 보관 파일을 덮어썼다")
	}
	if got := archived(t, repo); len(got) != 1 {
		t.Fatalf("보관 = %v", got)
	}
}

// 보관하지 않은 달의 상세 집계는 합치지 않고, 보관한 뒤에 합친다.
func TestCleanupWaitsForArchive(t *testing.T) {
	repo := archiveRepo(t)
	arc := newFakeArchive()
	arc.err = errors.New("storage down")
	h, clk := newRec(t, repo, func(o *Options) { o.Archive = arc; o.DetailRetentionDays = 2 })
	ctx := context.Background()
	flush := func() {
		rec(t, h, "/new", false)
		if err := h.Flush(ctx); err != nil {
			t.Fatal(err)
		}
	}
	october := func() int { return pageRows(t, repo) }

	flush() // 10월을 보관하지 못했으므로 합치지 않는다
	if october() != 4 {
		t.Fatalf("보관 전에 합쳤다: 행 = %d", october())
	}
	h.archiveNext(ctx) // 실패
	arc.err = nil
	clk.Advance(2 * time.Hour)
	h.archiveNext(ctx) // 10월
	h.archiveNext(ctx) // 11월
	clk.Advance(24 * time.Hour)
	flush() // 보관을 마쳤으므로 합친다 (10월의 세 시각 → 한 행)
	if got := october(); got != 2 {
		t.Fatalf("보관 뒤에 합치지 않았다: 행 = %d", got)
	}
}

// 보관을 쓰지 않으면(Archive 가 nil) 기다리지 않고 합친다.
func TestCleanupDoesNotWaitWithoutArchive(t *testing.T) {
	repo := archiveRepo(t)
	h, _ := newRec(t, repo, func(o *Options) { o.DetailRetentionDays = 2 })
	rec(t, h, "/new", false)
	if err := h.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := pageRows(t, repo); got != 2 {
		t.Fatalf("행 = %d, want 2", got)
	}
}
