package m1

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"
)

// E9. 재기동한 인스턴스가 쓰지 않으면 아무것도 올리지 않는가.
func TestIdleRestart(t *testing.T) {
	ctx := context.Background()
	c := newClient(t.TempDir())
	n := mustStart(t, c)
	n.write(t, 20000, 1000)
	n.sync(t)
	_ = n.close(ctx)

	c.ops.take()
	n = mustStart(t, c)
	if err := n.close(ctx); err != nil {
		t.Fatal(err)
	}
	t.Logf("복원 → 동기화 없이 Close : %s", c.ops.take())

	n = mustStart(t, c)
	c.ops.take()
	n.sync(t)
	t.Logf("복원 → 쓰기 없이 동기화 : %s", c.ops.take())
	_ = n.close(ctx)
}

// E10. 오래 이어 쓰면(내부 checkpoint 포함) 전체를 다시 올리는 일이 있는가.
func TestCheckpointSoak(t *testing.T) {
	c := newClient(t.TempDir())
	n := mustStart(t, c)
	defer n.close(context.Background())
	n.write(t, 5000, 1000) // 약 5MB
	n.sync(t)
	c.ops.take()
	var total, max int64
	big := 0
	for range 300 {
		n.write(t, 50, 1000)
		n.sync(t)
		b := c.ops.putBytes.Swap(0)
		total += b
		if b > max {
			max = b
		}
		if b > 2<<20 {
			big++
		}
	}
	t.Logf("50KB 쓰기 x 300 : 올린 합계 %dKB, 최대 %dKB, 2MB 넘는 업로드 %d회", total>>10, max>>10, big)
	expect(t, replicaRows(t, c), 20000)
}

// E11. DB 크기에 따른 재기동 비용. LAB_MB 로 크기를 준다. (로컬 디스크 기준이며 네트워크는 포함하지 않는다)
func TestRestartBySize(t *testing.T) {
	mb, _ := strconv.Atoi(os.Getenv("LAB_MB"))
	if mb == 0 {
		t.Skip("LAB_MB 없음")
	}
	ctx := context.Background()
	c := newClient(t.TempDir())
	n := mustStart(t, c)
	for range mb {
		n.write(t, 1000, 1000)
	}
	n.sync(t)
	_ = n.close(ctx)
	c.ops.take()

	from := time.Now()
	n = mustStart(t, c)
	boot := time.Since(from)
	c.ops.take()
	n.write(t, 10, 200)
	d := n.sync(t)
	t.Logf("DB 약 %dMB : 복원·기동 %v, 첫 동기화 %v, %s", mb, boot, d, c.ops.take())
	_ = n.close(ctx)
}
