package m1

import (
	"context"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cloud.google.com/go/storage"
	"github.com/benbjohnson/litestream/gs"
	"github.com/gtcheols/rcnd-licnt/experiments/m1/gcslease"
)

// 실제 GCS 를 쓰는 실험이다. LAB_BUCKET 이 있을 때만 실행하며, 실행마다 고유한 경로를 쓰고 끝나면 지운다.
func labBucket(t *testing.T) (*storage.Client, *storage.BucketHandle, string) {
	name := os.Getenv("LAB_BUCKET")
	if name == "" {
		t.Skip("LAB_BUCKET 없음")
	}
	cl, err := storage.NewClient(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	prefix := fmt.Sprintf("m1-local/%s-%d", t.Name(), time.Now().UnixNano())
	t.Cleanup(func() {
		ctx := context.Background()
		it := cl.Bucket(name).Objects(ctx, &storage.Query{Prefix: prefix})
		for {
			a, err := it.Next()
			if err != nil {
				break
			}
			_ = cl.Bucket(name).Object(a.Name).Delete(ctx)
		}
		_ = cl.Close()
	})
	return cl, cl.Bucket(name), prefix
}

// G1. 임대 : 한 번에 하나, 만료 후 인계, 잃은 쪽의 갱신 실패, 동시 획득
func TestGCSLease(t *testing.T) {
	_, bkt, prefix := labBucket(t)
	ctx := context.Background()
	const ttl = 2 * time.Second
	a := gcslease.New(bkt, prefix+"/lease", "A", ttl)
	b := gcslease.New(bkt, prefix+"/lease", "B", ttl)

	step := func(name string, f func() (any, error)) {
		from := time.Now()
		v, err := f()
		t.Logf("%-28s %-6v err=%v (%v)", name, v, err, time.Since(from).Round(time.Millisecond))
	}
	step("A 획득", func() (any, error) { return a.Acquire(ctx) })
	step("B 획득 (A 보유 중)", func() (any, error) { return b.Acquire(ctx) })
	step("A 갱신", func() (any, error) { return nil, a.Renew(ctx) })
	time.Sleep(ttl + 300*time.Millisecond)
	step("B 획득 (A 만료 후)", func() (any, error) { return b.Acquire(ctx) })
	if !b.Held() {
		t.Fatal("만료 후 인계 실패")
	}
	err := a.Renew(ctx)
	t.Logf("A 갱신 (B 가 가져간 뒤) : %v", err)
	if err != gcslease.ErrLost {
		t.Fatal("잃은 쪽의 갱신이 성공함")
	}
	step("B 반납", func() (any, error) { return nil, b.Release(ctx) })
	step("A 획득 (반납 후)", func() (any, error) { return a.Acquire(ctx) })
	_ = a.Release(ctx)

	// 동시 획득 : 빈 상태에서 12개가 동시에 시도하면 정확히 하나만 성공한다.
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			l := gcslease.New(bkt, prefix+"/race", fmt.Sprintf("N%d", i), time.Minute)
			if ok, err := l.Acquire(ctx); err != nil {
				t.Errorf("획득 오류: %v", err)
			} else if ok {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	t.Logf("동시 획득 12개 중 성공 %d개", wins.Load())
	if wins.Load() != 1 {
		t.Fatal("성공한 인스턴스가 하나가 아님")
	}
}

// G2. 실제 GCS 복제본으로 쓰기·동기화·복원·재기동. (이 컴퓨터에서의 지연은 Cloud Run 과 다르다)
func TestGCSReplica(t *testing.T) {
	_, _, prefix := labBucket(t)
	ctx := context.Background()
	g := gs.NewReplicaClient()
	g.Bucket, g.Path = os.Getenv("LAB_BUCKET"), prefix+"/db"
	c := &client{ReplicaClient: g}

	n := mustStart(t, c)
	n.write(t, 100, 200)
	t.Logf("첫 동기화 %v : %s", n.sync(t), c.ops.take())
	for range 3 {
		n.write(t, 10, 200)
		t.Logf("동기화 %v : %s", n.sync(t), c.ops.take())
	}
	if err := n.close(ctx); err != nil {
		t.Fatal(err)
	}
	c.ops.take()
	from := time.Now()
	expect(t, replicaRows(t, c), 130)
	t.Logf("복원 %v : %s", time.Since(from).Round(time.Millisecond), c.ops.take())

	n = mustStart(t, c)
	n.write(t, 10, 200)
	t.Logf("재기동 후 첫 동기화 %v : %s", n.sync(t), c.ops.take())
	_ = n.close(ctx)
	expect(t, replicaRows(t, c), 140)
}
