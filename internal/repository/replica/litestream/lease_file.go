package litestream

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/gtcheols/rcnd-licnt/internal/base/clock"
	"github.com/gtcheols/rcnd-licnt/internal/repository/replica"
)

// fileLease 는 파일 하나로 만든 작성 권한이다. 같은 컴퓨터의 여러 프로세스 사이에서만 유효하며,
// 파일 복제본으로 개발하고 시험할 때 쓴다. 읽고 쓰는 동안 잠금 파일(flock)로 서로 막는다.
type fileLease struct {
	path  string
	owner string
	ttl   time.Duration
	clock clock.Clock

	mu  sync.Mutex
	has bool
	at  time.Time
}

type leaseRecord struct {
	Owner     string `json:"owner"`
	ExpiresAt int64  `json:"expires_at"` // Unix 나노초
}

var _ replica.Lease = (*fileLease)(nil)

func newFileLease(dir, owner string, ttl time.Duration, clk clock.Clock) *fileLease {
	return &fileLease{path: filepath.Join(dir, "lease"), owner: owner, ttl: ttl, clock: clk}
}

// locked 는 잠금 파일을 잡고 현재 기록을 읽어 fn 에 넘긴다. fn 이 새 기록을 돌려주면 쓰고, nil 이면 지운다.
func (l *fileLease) locked(fn func(cur *leaseRecord) (next *leaseRecord, err error)) error {
	if err := os.MkdirAll(filepath.Dir(l.path), 0o755); err != nil {
		return err
	}
	lock, err := os.OpenFile(l.path+".lock", os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer func() { _ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN) }()

	var cur *leaseRecord
	if b, err := os.ReadFile(l.path); err == nil {
		cur = &leaseRecord{}
		if json.Unmarshal(b, cur) != nil {
			cur = nil // 깨진 기록은 없는 것으로 본다
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	next, err := fn(cur)
	if err != nil {
		return err
	}
	if next == nil {
		if err := os.Remove(l.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	b, _ := json.Marshal(next)
	tmp := l.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, l.path)
}

func (l *fileLease) record() *leaseRecord {
	return &leaseRecord{Owner: l.owner, ExpiresAt: l.clock.Now().Add(l.ttl).UnixNano()}
}

func (l *fileLease) Acquire(context.Context) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	got := false
	err := l.locked(func(cur *leaseRecord) (*leaseRecord, error) {
		if cur != nil && cur.Owner != l.owner && l.clock.Now().UnixNano() < cur.ExpiresAt {
			return cur, nil
		}
		got = true
		return l.record(), nil
	})
	if err != nil {
		return false, err
	}
	if got {
		l.has, l.at = true, l.clock.Now()
	}
	return got, nil
}

func (l *fileLease) Renew(context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.has {
		return replica.ErrLost
	}
	lost := false
	err := l.locked(func(cur *leaseRecord) (*leaseRecord, error) {
		if cur == nil || cur.Owner != l.owner {
			lost = true
			return cur, nil
		}
		return l.record(), nil
	})
	if err != nil {
		return err
	}
	if lost {
		l.has = false
		return replica.ErrLost
	}
	l.at = l.clock.Now()
	return nil
}

func (l *fileLease) Held() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.has
}

func (l *fileLease) Remaining() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.ttl - l.clock.Now().Sub(l.at)
}

func (l *fileLease) Release(context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.has {
		return nil
	}
	l.has = false
	return l.locked(func(cur *leaseRecord) (*leaseRecord, error) {
		if cur != nil && cur.Owner == l.owner {
			return nil, nil
		}
		return cur, nil
	})
}
