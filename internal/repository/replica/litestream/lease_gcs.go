package litestream

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"cloud.google.com/go/storage"
	"google.golang.org/api/googleapi"

	"github.com/gtcheols/rcnd-licnt/internal/repository/replica"
)

// gcsLease 는 GCS 객체 하나의 조건부 쓰기로 만든 작성 권한이다.
// 객체를 만들 때는 DoesNotExist, 갱신과 인계에는 GenerationMatch 를 건다. 만료 시각은 객체의 서버 갱신 시각에
// 메타데이터의 ttl 을 더해 정한다. (인스턴스의 시계에 의존하지 않기 위함) 이 방식은 Cloud Run 에서 확인했다.
type gcsLease struct {
	obj   *storage.ObjectHandle
	owner string
	ttl   time.Duration

	mu  sync.Mutex
	gen int64 // 내가 쓴 마지막 세대. 0 이면 권한 없음
	at  time.Time
}

var _ replica.Lease = (*gcsLease)(nil)

func newGCSLease(bkt *storage.BucketHandle, name, owner string, ttl time.Duration) *gcsLease {
	return &gcsLease{obj: bkt.Object(name), owner: owner, ttl: ttl}
}

func isPrecondition(err error) bool {
	var ge *googleapi.Error
	return errors.As(err, &ge) && (ge.Code == http.StatusPreconditionFailed || ge.Code == http.StatusNotFound)
}

func (l *gcsLease) put(ctx context.Context, cond storage.Conditions) (int64, error) {
	w := l.obj.If(cond).NewWriter(ctx)
	w.Metadata = map[string]string{"owner": l.owner, "ttl_ms": strconv.FormatInt(l.ttl.Milliseconds(), 10)}
	if err := w.Close(); err != nil {
		return 0, err
	}
	return w.Attrs().Generation, nil
}

func (l *gcsLease) Held() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.gen != 0
}

func (l *gcsLease) Remaining() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.ttl - time.Since(l.at)
}

// Acquire 는 권한을 얻으면 true 이다. 이미 내가 가지고 있으면 갱신한다.
func (l *gcsLease) Acquire(ctx context.Context) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	attrs, err := l.obj.Attrs(ctx)
	var gen int64
	switch {
	case errors.Is(err, storage.ErrObjectNotExist):
		gen, err = l.put(ctx, storage.Conditions{DoesNotExist: true})
	case err != nil:
		return false, err
	default:
		ttl, _ := strconv.ParseInt(attrs.Metadata["ttl_ms"], 10, 64)
		expired := time.Now().After(attrs.Updated.Add(time.Duration(ttl) * time.Millisecond))
		if attrs.Metadata["owner"] != l.owner && !expired {
			return false, nil
		}
		gen, err = l.put(ctx, storage.Conditions{GenerationMatch: attrs.Generation})
	}
	if err != nil {
		if isPrecondition(err) {
			return false, nil // 다른 인스턴스가 먼저 얻음
		}
		return false, err
	}
	l.gen, l.at = gen, time.Now()
	return true, nil
}

// Renew 는 권한을 이어 간다. 그 사이 다른 인스턴스가 가져갔으면 replica.ErrLost 이다.
func (l *gcsLease) Renew(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.gen == 0 {
		return replica.ErrLost
	}
	gen, err := l.put(ctx, storage.Conditions{GenerationMatch: l.gen})
	if err != nil {
		if isPrecondition(err) {
			l.gen = 0
			return replica.ErrLost
		}
		return err
	}
	l.gen, l.at = gen, time.Now()
	return nil
}

// Release 는 내가 쓴 세대일 때만 객체를 지운다.
func (l *gcsLease) Release(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.gen == 0 {
		return nil
	}
	err := l.obj.If(storage.Conditions{GenerationMatch: l.gen}).Delete(ctx)
	l.gen = 0
	if err != nil && !isPrecondition(err) {
		return fmt.Errorf("release: %w", err)
	}
	return nil
}
