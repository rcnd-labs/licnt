// Package gcslease 는 GCS 객체의 조건부 쓰기로 만든 작성 권한 임대(lease) 실험이다.
// 만료 판단은 객체의 서버 갱신 시각(Updated)과 객체 메타데이터의 ttl 로 한다.
package gcslease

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
)

var ErrLost = errors.New("작성 권한을 잃음")

type Lease struct {
	obj   *storage.ObjectHandle
	owner string
	ttl   time.Duration

	mu  sync.Mutex
	gen int64 // 내가 쓴 마지막 세대. 0 이면 권한 없음
	at  time.Time

	Ops struct{ Attrs, Write, Delete int } // 호출 횟수 (읽기, 쓰기, 삭제)
}

func New(bkt *storage.BucketHandle, name, owner string, ttl time.Duration) *Lease {
	return &Lease{obj: bkt.Object(name), owner: owner, ttl: ttl}
}

func (l *Lease) Held() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.gen != 0
}

func isPrecondition(err error) bool {
	var ge *googleapi.Error
	return errors.As(err, &ge) && (ge.Code == http.StatusPreconditionFailed || ge.Code == http.StatusNotFound)
}

func (l *Lease) put(ctx context.Context, cond storage.Conditions) (int64, error) {
	l.Ops.Write++
	w := l.obj.If(cond).NewWriter(ctx)
	w.Metadata = map[string]string{"owner": l.owner, "ttl_ms": strconv.FormatInt(l.ttl.Milliseconds(), 10)}
	if err := w.Close(); err != nil {
		return 0, err
	}
	return w.Attrs().Generation, nil
}

// Acquire 는 권한을 얻으면 true 를 돌려준다. 이미 내가 가지고 있으면 갱신한다.
func (l *Lease) Acquire(ctx context.Context) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.Ops.Attrs++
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

// Renew 는 권한을 이어 간다. 그 사이 다른 인스턴스가 가져갔으면 ErrLost 이다.
func (l *Lease) Renew(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.gen == 0 {
		return ErrLost
	}
	gen, err := l.put(ctx, storage.Conditions{GenerationMatch: l.gen})
	if err != nil {
		if isPrecondition(err) {
			l.gen = 0
			return ErrLost
		}
		return err
	}
	l.gen, l.at = gen, time.Now()
	return nil
}

// Remaining 은 마지막 갱신 기준 남은 시간이다.
func (l *Lease) Remaining() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.ttl - time.Since(l.at)
}

func (l *Lease) Release(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.gen == 0 {
		return nil
	}
	l.Ops.Delete++
	err := l.obj.If(storage.Conditions{GenerationMatch: l.gen}).Delete(ctx)
	l.gen = 0
	if err != nil && !isPrecondition(err) {
		return fmt.Errorf("release: %w", err)
	}
	return nil
}
