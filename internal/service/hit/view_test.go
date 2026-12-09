package hit

import (
	"context"
	"maps"
	"testing"
	"time"

	"github.com/rcnd-labs/rcnd-common/clocks"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

// 미반영분의 방문 판정은 DB 의 방문, 버퍼 안의 중복, 솔트 교체를 플러시와 같게 다루고 DB 에 쓰지 않는다.
func TestViewMatchesFlush(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRepo(t, model.Site{SiteID: "s", SiteCode: "c", Timezone: "UTC"})
	clock := clocks.NewFakeClock(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	rec := New(repo, Options{FlushInterval: 1000 * time.Hour, SessionTTL: 8 * time.Hour, SaltRotation: 8 * time.Hour, Clock: clock})
	hit := func(ip, path string) {
		t.Helper()
		if err := rec.Record(ctx, model.HitReq{SiteCode: "c", Path: path, IP: model.Private(ip), UserAgent: "Mozilla/5.0 Chrome/1"}); err != nil {
			t.Fatal(err)
		}
	}
	pending := func() (d model.Delta) {
		t.Helper()
		if err := rec.View(ctx, "s", func(_ context.Context, _ store.Reader, p model.Delta) error {
			d = p
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return d
	}
	site := model.TotalKey{SiteID: "s"}

	hit("1", "/a")
	if got := pending().Totals[site]; got != (model.Count{Views: 1, Visits: 1}) {
		t.Fatalf("솔트가 없을 때 = %+v", got)
	}
	if err := rec.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	clock.Advance(7 * time.Hour)
	hit("1", "/a") // DB 에 있는 방문
	hit("2", "/a")
	hit("2", "/a") // 버퍼 안의 중복
	clock.Advance(2 * time.Hour)
	hit("2", "/a") // 솔트가 바뀐 뒤에도 같은 방문
	hit("1", "/a") // 8시간이 지난 새 방문
	d := pending()
	if got := d.Totals[site]; got != (model.Count{Views: 5, Visits: 2}) {
		t.Fatalf("pending = %+v", got)
	}
	if got := repo.total(t, "s", ""); got != (model.Count{Views: 1, Visits: 1}) {
		t.Fatalf("View 가 DB 를 바꿨다: %+v", got)
	}
	if again := pending(); !maps.Equal(d.Totals, again.Totals) {
		t.Fatalf("다시 읽으면 달라진다: %+v", again.Totals)
	}
	if err := rec.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	if got := repo.total(t, "s", ""); got != (model.Count{Views: 6, Visits: 3}) {
		t.Fatalf("플러시 뒤 = %+v", got)
	}
}
