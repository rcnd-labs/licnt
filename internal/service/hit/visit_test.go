package hit

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

func send(t *testing.T, h *Recorder, in model.HitReq) {
	t.Helper()
	if err := h.Record(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if err := h.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestVisitLastsFromFirstHit(t *testing.T) {
	repo := newFakeRepo(t, site)
	h, clk := newRec(t, repo, nil)
	a := hitReq("code1", "/a", false)
	send(t, h, a)
	for range 2 { // 이후의 히트는 방문 유지 시간을 늘리지 않는다
		clk.Advance(3 * time.Hour)
		send(t, h, a)
	}
	if got := repo.total(t, "s1", "/a"); got != (model.Count{Views: 3, Visits: 1}) {
		t.Fatalf("8시간 안 = %+v, want 방문 1", got)
	}
	clk.Advance(2 * time.Hour) // 첫 히트에서 8시간
	send(t, h, a)
	if got := repo.total(t, "s1", "/a"); got != (model.Count{Views: 4, Visits: 2}) {
		t.Fatalf("8시간 뒤 = %+v, want 방문 2", got)
	}
}

// 솔트가 바뀌어도 직전 솔트의 해시를 보므로 방문이 중복되지 않는다. 보관하는 솔트는 둘뿐이다.
func TestSaltRotationDoesNotDuplicateVisit(t *testing.T) {
	repo := newFakeRepo(t, site)
	h, clk := newRec(t, repo, nil)
	other := hitReq("code1", "/x", false)
	other.IP = "192.0.2.9"
	send(t, h, other) // 첫 솔트를 만든다
	clk.Advance(7 * time.Hour)
	send(t, h, hitReq("code1", "/a", false))
	clk.Advance(2 * time.Hour) // 솔트 교체 시점을 지났고 방문은 아직 유효하다
	send(t, h, hitReq("code1", "/a", false))
	if got := repo.total(t, "s1", "/a"); got != (model.Count{Views: 2, Visits: 1}) {
		t.Fatalf("교체 직후 = %+v, want 방문 1", got)
	}
	for range 3 {
		clk.Advance(8 * time.Hour)
		send(t, h, hitReq("code1", "/a", false))
	}
	salts, err := repo.db.Reader().SelectSalts(context.Background())
	if err != nil || len(salts) != 2 {
		t.Fatalf("솔트 = %d, %v; want 2", len(salts), err)
	}
}

func TestDifferentVisitorsAndSameFlush(t *testing.T) {
	repo := newFakeRepo(t, site)
	h, _ := newRec(t, repo, nil)
	a, b, c := hitReq("code1", "/a", false), hitReq("code1", "/a", false), hitReq("code1", "/a", false)
	b.IP, c.UserAgent = "192.0.2.2", "Mozilla/5.0 (Macintosh) Safari/605"
	for _, in := range []model.HitReq{a, a, b, c, hitReq("code1", "/b", false)} {
		if err := h.Record(context.Background(), in); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := repo.total(t, "s1", "/a"); got != (model.Count{Views: 4, Visits: 3}) {
		t.Fatalf("/a = %+v", got)
	}
	if got := repo.total(t, "s1", ""); got != (model.Count{Views: 5, Visits: 3}) {
		t.Fatalf("사이트 = %+v, want 방문 3 (경로별 방문의 합과 다르다)", got)
	}
}

func TestBotsAndPrefetchAreIgnored(t *testing.T) {
	repo := newFakeRepo(t, site)
	h, _ := newRec(t, repo, nil)
	bot, empty, pre := hitReq("code1", "/a", false), hitReq("code1", "/a", false), hitReq("code1", "/a", false)
	bot.UserAgent = "Mozilla/5.0 (compatible; Googlebot/2.1)"
	empty.UserAgent, pre.Prefetch = "", true
	for _, in := range []model.HitReq{bot, empty, pre} {
		send(t, h, in)
	}
	if repo.writes != 0 {
		t.Fatalf("버린 히트를 반영했다 (writes=%d)", repo.writes)
	}
}

func TestPathLimit(t *testing.T) {
	repo := newFakeRepo(t, site)
	h, _ := newRec(t, repo, func(o *Options) { o.MaxPathsPerSite = 2 })
	for i := range 4 {
		send(t, h, hitReq("code1", fmt.Sprintf("/p%d", i), false))
	}
	send(t, h, hitReq("code1", "/p0", false)) // 이미 있는 경로는 계속 센다
	for path, want := range map[string]int64{"/p0": 2, "/p1": 1, "/p2": 0, "/p3": 0, "": 5} {
		if got := repo.total(t, "s1", path).Views; got != want {
			t.Errorf("%q = %d, want %d", path, got, want)
		}
	}
}

func TestDimensions(t *testing.T) {
	seoul := model.Site{SiteID: "s1", SiteCode: "code1", Timezone: "Asia/Seoul", Domain: "blog.example"}
	repo := newFakeRepo(t, seoul)
	h, clk := newRec(t, repo, nil)
	clk.Set(time.Date(2026, 12, 6, 16, 0, 0, 0, time.UTC)) // 서울은 다음 날
	var got model.Delta
	in := hitReq("code1", "/a", false)
	in.Referrer, in.ScreenWidth, in.AcceptLanguage = "https://Search.example/q?x=secret#f", 390, "ko-KR,ko;q=0.9,en;q=0.8"
	h.repo = captureRepo{fakeRepo: repo, delta: &got} // 간격이 지났으므로 Record 가 바로 플러시한다
	send(t, h, in)
	for kind, value := range map[model.Kind]string{
		model.KindReferrer: "https://search.example/q", model.KindBrowser: "Chrome", model.KindOS: "Windows",
		model.KindSize: "<600", model.KindLanguage: "ko",
	} {
		for _, path := range []string{"/a", ""} {
			k := model.DimKey{SiteID: "s1", Kind: kind, Path: path, Day: "2026-12-07", Value: value}
			if got.Dims[k] != (model.Count{Views: 1, Visits: 1}) {
				t.Errorf("%+v = %+v", k, got.Dims[k])
			}
		}
	}
	if len(got.Dims) != 10 {
		t.Errorf("항목 행 = %d, want 10: %+v", len(got.Dims), got.Dims)
	}
}

// captureRepo 는 반영하는 집계를 함께 남긴다.
type captureRepo struct {
	*fakeRepo
	delta *model.Delta
}

func (c captureRepo) Write(ctx context.Context, fn func(context.Context, store.Tx) error) error {
	return c.fakeRepo.Write(ctx, func(ctx context.Context, tx store.Tx) error {
		return fn(ctx, captureTx{Tx: tx, delta: c.delta})
	})
}

type captureTx struct {
	store.Tx
	delta *model.Delta
}

func (c captureTx) ApplyDelta(ctx context.Context, d model.Delta) error {
	*c.delta = d
	return c.Tx.ApplyDelta(ctx, d)
}
