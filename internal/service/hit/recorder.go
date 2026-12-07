// Package hit 은 히트를 받아 검증하고 메모리에 모았다가 플러시해 집계에 반영한다.
package hit

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/gtcheols/rcnd-common/logs"

	"github.com/gtcheols/rcnd-licnt/internal/base/clock"
	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

// 기본값. 03 의 "설정" 과 같다.
const (
	DefaultFlushInterval = 60 * time.Second
	DefaultFlushMaxHits  = 1000
	DefaultBufferMaxHits = 10000
	DefaultFlushTimeout  = 10 * time.Second
)

// 종료할 때 다른 인스턴스가 쓰는 중이면 이 간격으로 다시 시도한다. (합해 약 3초, 종료 마감 안)
const (
	closeAttempts  = 10
	closeRetryWait = 300 * time.Millisecond
)

// 로그 속성 이름.
const (
	LogKeyHits    = "hits"
	LogKeyDropped = "dropped"
	LogKeyMillis  = "ms"
	LogKeyError   = "error"
)

// Repo 는 Recorder 가 쓰는 데이터 접근이다. *repository.Repository 가 구현한다.
type Repo interface {
	Read(ctx context.Context, fn func(ctx context.Context, rd store.Reader) error) error
	Write(ctx context.Context, fn func(ctx context.Context, tx store.Tx) error) error
}

// Options 는 Recorder 의 설정이다. 0 은 기본값이다.
type Options struct {
	FlushInterval time.Duration // 마지막 플러시 시도 뒤 이 시간이 지나면 다음 수집 요청이 플러시한다
	FlushMaxHits  int           // 버퍼가 이 건수에 닿으면 간격 전에도 플러시한다
	BufferMaxHits int           // 플러시에 실패해 쌓일 수 있는 상한. 넘으면 새 히트를 버린다
	FlushTimeout  time.Duration // 플러시 한 번의 마감
	Clock         clock.Clock
}

func (o *Options) fill() {
	if o.FlushInterval <= 0 {
		o.FlushInterval = DefaultFlushInterval
	}
	if o.FlushMaxHits <= 0 {
		o.FlushMaxHits = DefaultFlushMaxHits
	}
	if o.BufferMaxHits <= 0 {
		o.BufferMaxHits = DefaultBufferMaxHits
	}
	if o.FlushTimeout <= 0 {
		o.FlushTimeout = DefaultFlushTimeout
	}
	if o.Clock == nil {
		o.Clock = clock.System()
	}
}

// Recorder 는 히트를 모으고 플러시한다. 요청 밖에서 도는 작업은 없다.
// 플러시는 조건을 만족한 수집 요청이 직접 하고, 종료할 때는 Close 가 한다.
type Recorder struct {
	repo Repo
	opts Options

	siteMu sync.RWMutex
	sites  map[string]model.Site // 사이트 코드로 찾는 캐시

	flushMu sync.Mutex // 플러시를 하나씩 실행한다

	mu          sync.Mutex // 아래 값을 보호한다
	buf         model.Delta
	buffered    int
	dropped     int64
	lastAttempt time.Time
	lastFlushAt time.Time
	flushOK     bool
	replPending bool // DB 에는 반영했으나 복제하지 못한 변경이 있다
}

// New 는 Recorder 를 만든다. 첫 플러시는 FlushInterval 뒤의 수집 요청이 한다.
func New(repo Repo, opts Options) *Recorder {
	opts.fill()
	return &Recorder{
		repo: repo, opts: opts, sites: map[string]model.Site{},
		buf: newDelta(), lastAttempt: opts.Clock.Now(), flushOK: true,
	}
}

func (h *Recorder) site(ctx context.Context, code string) (model.Site, error) {
	h.siteMu.RLock()
	s, ok := h.sites[code]
	h.siteMu.RUnlock()
	if ok {
		return s, nil
	}
	err := h.repo.Read(ctx, func(ctx context.Context, rd store.Reader) (err error) {
		s, err = rd.GetSiteByCode(ctx, code)
		return err
	})
	if err != nil {
		return model.Site{}, err
	}
	h.siteMu.Lock()
	h.sites[code] = s
	h.siteMu.Unlock()
	return s, nil
}

// Record 는 히트 하나를 검증해 버퍼에 더한다. 플러시 조건을 만족하면 이 요청이 플러시를 수행한다.
// 플러시에 실패해도 히트는 버퍼에 있으므로 오류를 돌려주지 않는다.
func (h *Recorder) Record(ctx context.Context, in model.HitReq) error {
	if in.SiteCode == "" {
		return badRequest("site_code is required")
	}
	path, err := normalize(in.Path, in.Event)
	if err != nil {
		return err
	}
	site, err := h.site(ctx, in.SiteCode)
	if err != nil {
		return err
	}

	now := h.opts.Clock.Now()
	h.mu.Lock()
	if h.buffered >= h.opts.BufferMaxHits {
		h.dropped++
		h.mu.Unlock()
		return nil
	}
	addView(h.buf, site.SiteID, path, in.Event, now.UTC().Truncate(time.Hour).Unix())
	h.buffered++
	due := h.buffered >= h.opts.FlushMaxHits || now.Sub(h.lastAttempt) >= h.opts.FlushInterval
	h.mu.Unlock()

	if due {
		if err := h.flush(ctx, true); err != nil {
			logs.WarnContext(ctx, "flush failed", LogKeyError, err.Error())
		}
	}
	return nil
}

// Flush 는 모은 히트를 지금 반영한다.
func (h *Recorder) Flush(ctx context.Context) error { return h.flush(ctx, false) }

// detach 가 참이면 플러시는 ctx 의 취소를 따르지 않는다. (수집 요청의 방문자가 연결을 끊어도 중단되지 않게 함)
// 거짓이면 ctx 의 마감 안에 끝낸다. (종료할 때)
func (h *Recorder) flush(ctx context.Context, detach bool) error {
	h.flushMu.Lock()
	defer h.flushMu.Unlock()

	now := h.opts.Clock.Now()
	h.mu.Lock()
	h.lastAttempt = now
	delta, n := h.buf, h.buffered
	h.buf, h.buffered = newDelta(), 0
	pending := h.replPending
	h.mu.Unlock()
	if delta.IsEmpty() && !pending {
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
	err := h.repo.Write(fctx, func(ctx context.Context, tx store.Tx) error {
		if delta.IsEmpty() {
			return nil // 복제만 다시 시도한다
		}
		deleted = 0
		for id := range siteIDs(delta) {
			if _, err := tx.GetSite(ctx, id); errors.Is(err, model.ErrSiteNotFound) {
				dropSite(delta, id) // 삭제된 사이트의 히트는 반영하지 않는다
				deleted++
			} else if err != nil {
				return err
			}
		}
		if delta.IsEmpty() {
			return nil
		}
		return tx.ApplyDelta(ctx, delta)
	})

	h.mu.Lock()
	defer h.mu.Unlock()
	h.flushOK = err == nil
	switch model.CodeOf(err) {
	case "":
		h.replPending = false
		h.lastFlushAt = h.opts.Clock.Now()
		logs.InfoContext(ctx, "flushed", LogKeyHits, n, "deleted_sites", deleted, LogKeyMillis, h.opts.Clock.Now().Sub(from).Milliseconds())
	case model.CodeReplicationFailed:
		// DB 에는 반영했다. 다시 더하면 두 번 세므로 버퍼에 되돌리지 않고 복제만 다시 시도한다.
		h.replPending = true
		h.lastFlushAt = h.opts.Clock.Now()
	default:
		merge(h.buf, delta) // 반영하지 못했으므로 되돌린다
		h.buffered += n
	}
	return err
}

// Status 는 버퍼의 상태이다.
func (h *Recorder) Status() model.BufferStatus {
	h.mu.Lock()
	defer h.mu.Unlock()
	return model.BufferStatus{Buffered: h.buffered, Dropped: h.dropped, LastFlushAt: h.lastFlushAt, FlushOK: h.flushOK}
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
	if h.buffered > 0 {
		h.dropped += int64(h.buffered)
		logs.WarnContext(ctx, "dropped hits at close", LogKeyDropped, h.buffered)
		h.buf, h.buffered = newDelta(), 0
	}
	return err
}
