// Package hit 은 히트를 받아 검증하고 메모리에 모았다가 플러시해 집계에 반영한다.
package hit

import (
	"context"
	"sync"
	"time"

	"github.com/rcnd-labs/rcnd-common/clocks"
	"github.com/rcnd-labs/rcnd-common/logs"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

// 기본값. 03 의 "설정" 과 같다.
const (
	DefaultFlushInterval = 60 * time.Second
	DefaultFlushMaxHits  = 1000
	DefaultBufferMaxHits = 10000
	DefaultFlushTimeout  = 10 * time.Second
	DefaultSessionTTL    = 8 * time.Hour
	DefaultSaltRotation  = 8 * time.Hour
	DefaultMaxPaths      = 10000
	DefaultMaxValues     = 500
	DefaultDetailDays    = 90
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
	// SessionTTL 은 방문 유지 시간이다. SaltRotation 은 이보다 짧지 않아야 한다. (설정이 검사한다)
	SessionTTL      time.Duration
	SaltRotation    time.Duration
	MaxPathsPerSite int // 사이트의 경로 수 상한. 넘는 새 경로는 사이트 전체에만 반영한다
	MaxValuesPerDay int // 사이트의 한 날짜·종류별 서로 다른 항목 값의 상한. 넘는 새 값은 model.ValueOther 로 합산한다
	// DetailRetentionDays 는 시간 단위 집계와 페이지별 항목 집계를 남기는 일수이다.
	DetailRetentionDays int
	// Archive 는 월별 보관 파일의 저장소이다. nil 이면 보관하지 않으며 상세 집계를 보관을 기다리지 않고 합친다.
	Archive Archive
	// ArchiveTmpDir 은 보관 파일을 만드는 디렉터리이다. 비우면 시스템 임시 디렉터리이다.
	ArchiveTmpDir string
	Clock         clocks.Clock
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
	if o.SessionTTL <= 0 {
		o.SessionTTL = DefaultSessionTTL
	}
	if o.SaltRotation <= 0 {
		o.SaltRotation = DefaultSaltRotation
	}
	if o.MaxPathsPerSite <= 0 {
		o.MaxPathsPerSite = DefaultMaxPaths
	}
	if o.MaxValuesPerDay <= 0 {
		o.MaxValuesPerDay = DefaultMaxValues
	}
	if o.DetailRetentionDays <= 0 {
		o.DetailRetentionDays = DefaultDetailDays
	}
	if o.Clock == nil {
		o.Clock = clocks.SystemClock()
	}
}

// Recorder 는 히트를 모으고 플러시한다. 요청 밖에서 도는 작업은 없다.
// 플러시는 조건을 만족한 수집 요청이 직접 하고, 종료할 때는 Close 가 한다.
type Recorder struct {
	repo Repo
	opts Options

	siteMu  sync.RWMutex
	sites   map[string]model.Site // 사이트 코드로 찾는 캐시
	siteGen uint64                // 캐시를 비운 횟수

	archiveMu      sync.Mutex // 보관은 한 번에 하나씩 한다. 이미 하고 있으면 건너뛴다
	archiveRetryAt time.Time  // 이 시각 전에는 보관을 다시 시도하지 않는다 (archiveMu 로 보호)

	flushMu sync.RWMutex // 플러시는 하나씩(Lock), View 는 플러시가 없는 동안 함께(RLock) 실행한다

	mu          sync.Mutex  // 아래 값을 보호한다
	buf         []model.Hit // IP 주소와 User-Agent 를 담으므로 메모리에만 두고 반영하면 버린다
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
		lastAttempt: opts.Clock.Now(), flushOK: true,
	}
}

func (h *Recorder) site(ctx context.Context, code string) (model.Site, error) {
	h.siteMu.RLock()
	s, ok := h.sites[code]
	gen := h.siteGen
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
	if gen == h.siteGen { // 읽는 사이에 캐시를 비웠으면 예전 값일 수 있어 담지 않는다
		h.sites[code] = s
	}
	h.siteMu.Unlock()
	return s, nil
}

// Record 는 히트 하나를 검증·분류해 버퍼에 더한다. 플러시 조건을 만족하면 이 요청이 플러시를 수행한다.
// 봇, 미리 읽기, 수집 제외 대상은 버리고 성공으로 돌려준다. 플러시에 실패해도 히트는 버퍼에 있으므로 오류를 돌려주지 않는다.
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
	ua := string(in.UserAgent)
	if in.Prefetch || isBot(ua) || excluded(site, in) {
		return nil
	}

	loc, err := time.LoadLocation(site.Timezone)
	if err != nil {
		loc = time.UTC
	}
	now := h.opts.Clock.Now()
	ht := model.Hit{
		SiteID: site.SiteID, Path: path, Event: in.Event, At: now.UTC(), Location: loc,
		IP: in.IP, UserAgent: in.UserAgent,
		Referrer: referrer(in.Referrer, hostOf(in.Origin), site.Domain),
		Browser:  classify(ua, browserRules), OS: classify(ua, osRules),
		Size: sizeClass(in.ScreenWidth), Language: language(in.AcceptLanguage),
		Campaign: campaign(in.Query),
	}

	h.mu.Lock()
	if len(h.buf) >= h.opts.BufferMaxHits {
		h.dropped++
		h.mu.Unlock()
		return nil
	}
	h.buf = append(h.buf, ht)
	due := len(h.buf) >= h.opts.FlushMaxHits || now.Sub(h.lastAttempt) >= h.opts.FlushInterval
	h.mu.Unlock()

	if due {
		if err := h.flush(ctx, true); err != nil {
			logs.WarnContext(ctx, "flush failed", LogKeyError, err.Error())
		}
	}
	return nil
}

// ForgetSites 는 사이트 캐시를 비운다. 사이트를 바꾸거나 지운 뒤에 부른다.
func (h *Recorder) ForgetSites() {
	h.siteMu.Lock()
	defer h.siteMu.Unlock()
	h.siteGen++
	clear(h.sites)
}

// Status 는 버퍼의 상태이다.
func (h *Recorder) Status() model.BufferStatus {
	h.mu.Lock()
	defer h.mu.Unlock()
	return model.BufferStatus{Buffered: len(h.buf), Dropped: h.dropped, LastFlushAt: h.lastFlushAt, FlushOK: h.flushOK}
}
