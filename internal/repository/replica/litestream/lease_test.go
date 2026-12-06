package litestream

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gtcheols/rcnd-licnt/internal/base/clock"
	"github.com/gtcheols/rcnd-licnt/internal/repository/replica"
)

func TestFileLease(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	clk := clock.NewFake(time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC))
	a := newFileLease(dir, "a", 30*time.Second, clk)
	b := newFileLease(dir, "b", 30*time.Second, clk)

	if ok, err := a.Acquire(ctx); err != nil || !ok || !a.Held() {
		t.Fatalf("a 가 권한을 얻지 못했다: ok=%v err=%v", ok, err)
	}
	if ok, err := b.Acquire(ctx); err != nil || ok {
		t.Fatalf("a 가 가진 동안 b 가 얻었다: ok=%v err=%v", ok, err)
	}
	clk.Advance(20 * time.Second)
	if err := a.Renew(ctx); err != nil {
		t.Fatal(err)
	}
	clk.Advance(20 * time.Second) // 갱신한 뒤 20초라 아직 유효하다
	if ok, _ := b.Acquire(ctx); ok {
		t.Fatal("갱신했는데 b 가 얻었다")
	}
	clk.Advance(11 * time.Second) // 만료
	if ok, err := b.Acquire(ctx); err != nil || !ok {
		t.Fatalf("만료 뒤 b 가 얻지 못했다: ok=%v err=%v", ok, err)
	}
	if err := a.Renew(ctx); !errors.Is(err, replica.ErrLost) || a.Held() {
		t.Fatalf("가져간 뒤 a 의 갱신 = %v, held=%v, want ErrLost", err, a.Held())
	}
	if err := b.Release(ctx); err != nil || b.Held() {
		t.Fatal(err)
	}
	if ok, _ := a.Acquire(ctx); !ok {
		t.Fatal("반납한 뒤 a 가 얻지 못했다")
	}
}

// 여럿이 동시에 시도해도 하나만 얻는다.
func TestFileLeaseOneWinner(t *testing.T) {
	dir := t.TempDir()
	clk := clock.NewFake(time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC))
	var wins atomic.Int64
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			l := newFileLease(dir, string(rune('a'+i)), time.Minute, clk)
			if ok, err := l.Acquire(context.Background()); err == nil && ok {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("동시에 12 개가 시도해 %d 개가 얻었다, want 1", wins.Load())
	}
}

func TestNewLeaseSelectsByScheme(t *testing.T) {
	if l, err := NewLease("file://"+t.TempDir(), "x", time.Second, nil); err != nil || l == nil {
		t.Fatalf("file: %v", err)
	}
	if _, err := NewLease("s3://bucket/path", "x", time.Second, nil); err == nil {
		t.Fatal("지원하지 않는 방식을 받았다")
	}
}
