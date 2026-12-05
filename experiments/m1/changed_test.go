package m1

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/benbjohnson/litestream"
	"github.com/superfly/ltx"
)

// latestL0 는 복제본의 마지막 L0 TXID 이다. (목록 조회 1회)
func latestL0(t testing.TB, c *client) ltx.TXID {
	t.Helper()
	info, err := litestream.NewReplicaWithClient(litestream.NewDB(filepath.Join(t.TempDir(), "x.db")), c).
		MaxLTXFileInfo(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	return info.MaxTXID
}

func restoredTXID(t testing.TB, c *client) ltx.TXID {
	t.Helper()
	opt := litestream.NewRestoreOptions()
	opt.OutputPath = filepath.Join(t.TempDir(), "r.db")
	txid, err := litestream.NewReplicaWithClient(nil, c).RestoreWithTXID(context.Background(), opt)
	if err != nil {
		t.Fatal(err)
	}
	return txid
}

// E12. 복원한 TXID 와 마지막 L0 TXID 를 비교해 "복원한 뒤 복제본이 바뀌었는지" 알 수 있다.
// 압축과 L0 정리를 한 뒤에도 성립해야 한다.
func TestChangedByTXID(t *testing.T) {
	ctx := context.Background()
	c := newClient(t.TempDir())
	n := mustStart(t, c)
	defer n.close(ctx)
	for range 5 {
		n.write(t, 10, 200)
		n.sync(t)
	}
	got := restoredTXID(t, c)
	c.ops.take()
	last := latestL0(t, c)
	t.Logf("복원 TXID=%v, L0 마지막=%v : %s", got, last, c.ops.take())
	if got != last {
		t.Fatal("바뀌지 않았는데 다름")
	}
	n.write(t, 10, 200)
	n.sync(t)
	if latestL0(t, c) <= got {
		t.Fatal("바뀐 것을 알 수 없음")
	}

	n.ldb.L0Retention = time.Nanosecond
	if _, err := n.ldb.Compact(ctx, 1); err != nil {
		t.Fatal(err)
	}
	got, last = restoredTXID(t, c), latestL0(t, c)
	t.Logf("압축·L0 정리 후 : 복원 TXID=%v, L0 마지막=%v", got, last)
	if got != last {
		t.Fatal("정리 후 L0 마지막이 복원 TXID 와 다름")
	}
}
