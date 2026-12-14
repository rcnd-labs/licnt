package hit

import (
	"context"
	"errors"
	"time"

	"github.com/rcnd-labs/rcnd-common/logs"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

// 종료할 때 다른 인스턴스가 쓰는 중이면 이 간격으로 다시 시도한다. (합해 약 3초, 종료 마감 안)
const (
	closeAttempts  = 10
	closeRetryWait = 300 * time.Millisecond
)

// 플러시 한 번에 지우는 만료된 방문자 해시의 상한.
const expiredVisitsLimit = 1000

// Flush 는 모은 히트를 지금 반영한다.
func (h *Recorder) Flush(ctx context.Context) error { return h.flush(ctx, false) }

// detach 가 참이면 플러시는 ctx 의 취소를 따르지 않는다. (수집 요청의 방문자가 연결을 끊어도 중단되지 않게 함)
// 거짓이면 ctx 의 마감 안에 끝낸다. (종료할 때)
func (h *Recorder) flush(ctx context.Context, detach bool) error {
	err := h.flushLocked(ctx, detach)
	if err == nil && detach { // 수집 요청이 시작한 플러시만 보관한다. 종료할 때는 하지 않는다
		h.archiveNext(context.WithoutCancel(ctx))
	}
	return err
}

func (h *Recorder) flushLocked(ctx context.Context, detach bool) error {
	h.flushMu.Lock()
	defer h.flushMu.Unlock()

	now := h.opts.Clock.Now()
	h.mu.Lock()
	h.lastAttempt = now
	hits := h.buf
	h.buf = nil
	pending := h.replPending
	h.mu.Unlock()
	if len(hits) == 0 && !pending {
		return nil
	}

	base := ctx
	if detach {
		base = context.WithoutCancel(ctx)
	}
	fctx, cancel := context.WithTimeout(base, h.opts.FlushTimeout)
	defer cancel()
	from := h.opts.Clock.Now()
	var deleted int
	err := h.repo.Write(fctx, func(ctx context.Context, tx store.Tx) (err error) {
		if len(hits) == 0 {
			return nil // 복제만 다시 시도한다
		}
		deleted, err = h.apply(ctx, tx, hits)
		return err
	})

	h.mu.Lock()
	defer h.mu.Unlock()
	h.flushOK = err == nil
	switch model.CodeOf(err) {
	case "":
		h.replPending = false
		h.lastFlushAt = h.opts.Clock.Now()
		logs.InfoContext(ctx, "flushed", LogKeyHits, len(hits), "deleted_sites", deleted, LogKeyMillis, h.opts.Clock.Now().Sub(from).Milliseconds())
	case model.CodeReplicationFailed:
		// DB 에는 반영했다. 다시 더하면 두 번 세므로 버퍼에 되돌리지 않고 복제만 다시 시도한다.
		h.replPending = true
		h.lastFlushAt = h.opts.Clock.Now()
	default:
		h.buf = append(hits, h.buf...) // 반영하지 못했으므로 되돌린다. 방문 판정이 순서를 따르게 앞에 둔다
	}
	return err
}

// apply 는 히트를 판정·합산해 트랜잭션에 반영한다. 삭제된 사이트의 히트는 버리고 그 사이트 수를 돌려준다.
// 방문 판정은 최신 DB 를 보아야 하므로 작성 권한을 가진 쓰기 안에서 한다.
func (h *Recorder) apply(ctx context.Context, tx store.Tx, hits []model.Hit) (int, error) {
	d, deleted, err := h.sum(ctx, tx, hits)
	if err != nil {
		return 0, err
	}
	if !d.IsEmpty() {
		if err := tx.ApplyDelta(ctx, d); err != nil {
			return 0, err
		}
	}
	if err := h.cleanup(ctx, tx); err != nil {
		return 0, err
	}
	return deleted, tx.DeleteExpiredVisits(ctx, h.opts.Clock.Now(), expiredVisitsLimit)
}

// sum 은 히트의 방문을 판정해 DB 에 더할 집계를 만든다. 두 번째 값은 삭제된 사이트의 수이다.
func (h *Recorder) sum(ctx context.Context, tx judge, hits []model.Hit) (model.Delta, int, error) {
	d := newDelta()
	v, err := newVisits(ctx, tx, h.opts.SessionTTL, h.opts.SaltRotation)
	if err != nil {
		return d, 0, err
	}
	paths := &pathLimit{tx: tx, max: h.opts.MaxPathsPerSite, known: map[pathKey]bool{}, counts: map[pathKey]int{}}
	values := &valueLimit{tx: tx, max: h.opts.MaxValuesPerDay, known: map[valueKey]bool{}, counts: map[dayKind]int{}}
	sites := map[string]bool{} // 사이트가 있는지
	deleted := 0
	for _, ht := range hits {
		exists, checked := sites[ht.SiteID]
		if !checked {
			_, err := tx.GetSite(ctx, ht.SiteID)
			if err != nil && !errors.Is(err, model.ErrSiteNotFound) {
				return d, 0, err
			}
			exists = err == nil
			sites[ht.SiteID] = exists
			if !exists {
				deleted++
			}
		}
		if !exists {
			continue
		}

		var dims []dimValue
		if !ht.Event {
			if dims, err = values.resolve(ctx, ht); err != nil {
				return d, 0, err
			}
		}

		// 이벤트는 이벤트 이름의 행만, 페이지뷰는 경로의 행과 사이트 전체의 행에 반영한다.
		var targets []string
		ok, err := paths.allow(ctx, ht.SiteID, ht.Path, ht.Event)
		if err != nil {
			return d, 0, err
		}
		if ok {
			targets = append(targets, ht.Path)
		}
		if !ht.Event {
			targets = append(targets, "")
		}
		for _, p := range targets {
			visit, err := v.isNew(ctx, ht, p, ht.Event)
			if err != nil {
				return d, 0, err
			}
			add(d, ht, p, visit, dims)
		}
	}
	return d, deleted, nil
}

type pathKey struct {
	siteID, path string
	event        bool
}

// pathLimit 은 사이트의 경로 수 상한을 적용한다. (임의의 경로로 DB 가 늘어나는 것을 막는다)
type pathLimit struct {
	tx     judge
	max    int
	known  map[pathKey]bool // 판정한 경로
	counts map[pathKey]int  // 사이트(path 는 빈 값)의 경로 수
}

// allow 는 이 경로의 행을 둘 수 있으면 참이다. 이미 있는 경로는 항상 둘 수 있다.
func (l *pathLimit) allow(ctx context.Context, siteID, path string, event bool) (bool, error) {
	k := pathKey{siteID, path, event}
	if ok, done := l.known[k]; done {
		return ok, nil
	}
	exists, err := l.tx.ExistsPath(ctx, siteID, path, event)
	if err != nil {
		return false, err
	}
	ok := exists
	if !exists {
		site := pathKey{siteID: siteID, event: event}
		n, counted := l.counts[site]
		if !counted {
			if n, err = l.tx.CountPaths(ctx, siteID, event); err != nil {
				return false, err
			}
		}
		if ok = n < l.max; ok {
			n++
		}
		l.counts[site] = n
	}
	l.known[k] = ok
	return ok, nil
}

type valueKey struct {
	siteID string
	kind   model.Kind
	day    string
	value  string
}

type dayKind struct {
	siteID string
	kind   model.Kind
	day    string
}

// valueLimit 은 사이트의 한 날짜·종류에서 서로 다른 항목 값의 수 상한을 적용한다.
// (위조한 유입 경로나 캠페인 값으로 DB 가 늘어나는 것을 막는다) 판단은 사이트 전체의 행을 기준으로 하고,
// 같은 날의 페이지별 행도 같은 결과를 따른다.
type valueLimit struct {
	tx     store.Reader
	max    int
	known  map[valueKey]bool // 이번 합산에서 판단한 값. 참이면 허용
	counts map[dayKind]int   // 판단을 시작할 때 읽은 값의 수에 이번에 허용한 값을 더한 수
}

// resolve 는 히트의 항목 값에 상한을 적용한다. 상한을 넘는 새 값은 model.ValueOther 로 바꾼다.
func (l *valueLimit) resolve(ctx context.Context, h model.Hit) ([]dimValue, error) {
	dims := dimValues(h)
	day := hitDay(h)
	for i, dim := range dims {
		if dim.value == "" || dim.value == model.ValueOther {
			continue // 직접 방문과 합산 값은 늘 허용한다
		}
		k := valueKey{h.SiteID, dim.kind, day, dim.value}
		allowed, done := l.known[k]
		if !done {
			var err error
			if allowed, err = l.allow(ctx, k); err != nil {
				return nil, err
			}
			l.known[k] = allowed
		}
		if !allowed {
			dims[i].value = model.ValueOther
		}
	}
	return dims, nil
}

func (l *valueLimit) allow(ctx context.Context, k valueKey) (bool, error) {
	exists, err := l.tx.ExistsValue(ctx, k.siteID, k.kind, k.day, k.value)
	if err != nil || exists {
		return exists, err
	}
	dk := dayKind{k.siteID, k.kind, k.day}
	n, counted := l.counts[dk]
	if !counted {
		if n, err = l.tx.CountValues(ctx, k.siteID, k.kind, k.day); err != nil {
			return false, err
		}
	}
	ok := n < l.max
	if ok {
		n++
	}
	l.counts[dk] = n
	return ok, nil
}

// Close 는 마지막 플러시를 한다. 작성 권한을 얻지 못하면 잠시 다시 시도한다.
// 그래도 반영하지 못한 히트는 버리고 버린 수를 기록한다.
func (h *Recorder) Close(ctx context.Context) error {
	err := h.flush(ctx, false)
retry:
	for i := 1; i < closeAttempts && model.CodeOf(err) == model.CodeNotWriter; i++ {
		select {
		case <-ctx.Done():
			break retry
		case <-time.After(closeRetryWait):
			err = h.flush(ctx, false)
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if n := len(h.buf); n > 0 {
		h.dropped += int64(n)
		logs.WarnContext(ctx, "dropped hits at close", LogKeyDropped, n)
		h.buf = nil
	}
	return err
}
