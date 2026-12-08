package hit

import (
	"context"
	"slices"
	"time"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

// View 는 DB 값(rd)과 사이트의 미반영분(pending)을 겹침 없이 함께 읽게 한다.
// fn 이 실행되는 동안에는 플러시가 버퍼와 DB 를 바꾸지 않는다.
//
// 미반영분의 방문 수는 플러시와 같은 규칙으로 판정하되 DB 에는 쓰지 않는다. 그 사이 다른 인스턴스가
// 반영한 것이 있으면 플러시한 뒤의 값과 다를 수 있다.
func (h *Recorder) View(ctx context.Context, siteID string,
	fn func(ctx context.Context, rd store.Reader, pending model.Delta) error) error {
	h.flushMu.RLock()
	defer h.flushMu.RUnlock()

	h.mu.Lock()
	hits := slices.Clone(h.buf)
	h.mu.Unlock()
	hits = slices.DeleteFunc(hits, func(ht model.Hit) bool { return ht.SiteID != siteID })

	return h.repo.Read(ctx, func(ctx context.Context, rd store.Reader) error {
		pending := newDelta()
		if len(hits) > 0 {
			var err error
			if pending, _, err = h.sum(ctx, &overlay{Reader: rd, visits: map[visitKey]time.Time{}}, hits); err != nil {
				return err
			}
		}
		return fn(ctx, rd, pending)
	})
}

type visitKey struct {
	siteID, path string
	event        bool
	hash         string
}

// overlay 는 판정 중에 생기는 방문을 메모리에만 두는 judge 이다.
type overlay struct {
	store.Reader
	visits map[visitKey]time.Time
}

// InsertSalt 는 아무것도 하지 않는다. 새 솔트는 visits 가 갖고 있고, DB 에 없는 솔트의 방문은 위 map 에서만 찾는다.
func (o *overlay) InsertSalt(context.Context, model.Salt) error { return nil }

func (o *overlay) UpsertVisit(_ context.Context, v model.Visit) error {
	o.visits[visitKey{v.SiteID, v.Path, v.IsEvent, string(v.Hash)}] = v.ExpiresAt
	return nil
}

func (o *overlay) DeleteExpiredVisits(context.Context, time.Time, int) error { return nil }

func (o *overlay) ExistsVisit(ctx context.Context, siteID, path string, event bool, hashes [][]byte, at time.Time) (bool, error) {
	for _, hash := range hashes {
		if exp, ok := o.visits[visitKey{siteID, path, event, string(hash)}]; ok && exp.After(at) {
			return true, nil
		}
	}
	return o.Reader.ExistsVisit(ctx, siteID, path, event, hashes, at)
}
