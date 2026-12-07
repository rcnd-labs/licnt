package m1

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/benbjohnson/litestream"
)

// E1. 쓰기 → 동기화 → 복원이 성립하고, 동기화를 부르지 않으면 아무것도 올라가지 않는다.
func TestExplicitSyncOnly(t *testing.T) {
	c := newClient(t.TempDir())
	before := runtime.NumGoroutine()
	n := mustStart(t, c)
	defer n.close(context.Background())

	n.write(t, 100, 200)
	d := n.sync(t)
	t.Logf("첫 동기화 %v : %s", d, c.ops.take())
	expect(t, replicaRows(t, c), 100)
	c.ops.take()

	n.write(t, 50, 200)
	time.Sleep(3 * time.Second) // 기본 MonitorInterval, SyncInterval(1초)보다 길게
	idle := c.ops.take()
	t.Logf("동기화 없이 3초 : %s", idle)
	t.Logf("고루틴 수 : 시작 전 %d, 열린 뒤 %d", before, runtime.NumGoroutine())
	expect(t, replicaRows(t, c), 100)
	c.ops.take()

	d = n.sync(t)
	t.Logf("두 번째 동기화 %v : %s", d, c.ops.take())
	expect(t, replicaRows(t, c), 150)

	c.ops.take()
	d = n.sync(t)
	t.Logf("변경 없는 동기화 %v : %s", d, c.ops.take())
}

// E2. 새 인스턴스가 복원한 뒤 같은 복제본에 이어 쓸 수 있고, 재기동마다 전체를 다시 올리지 않는다.
func TestRestartCycles(t *testing.T) {
	ctx := context.Background()
	c := newClient(t.TempDir())
	n := mustStart(t, c)
	n.write(t, 20000, 1000) // 약 20MB
	d := n.sync(t)
	t.Logf("초기 데이터 동기화 %v : %s", d, c.ops.take())
	if err := n.close(ctx); err != nil {
		t.Fatal(err)
	}
	rows := 20000
	for i := range 10 {
		c.ops.take()
		from := time.Now()
		n = mustStart(t, c)
		boot, bootOps := time.Since(from), c.ops.take()
		n.write(t, 10, 200)
		rows += 10
		d = n.sync(t)
		first := c.ops.take()
		n.write(t, 10, 200)
		rows += 10
		d2 := n.sync(t)
		second := c.ops.take()
		if i < 3 {
			t.Logf("#%d 기동 %v : %s", i, boot, bootOps)
			t.Logf("#%d 기동 후 첫 동기화 %v : %s", i, d, first)
			t.Logf("#%d 다음 동기화 %v : %s", i, d2, second)
		}
		t.Logf("#%d txid=%v", i, n.txid(t))
		if err := n.close(ctx); err != nil {
			t.Fatal(err)
		}
		expect(t, replicaRows(t, c), rows)
	}
}

// E3. 동기화하지 않은 변경이 있어도 Close 가 마지막으로 올린다. (SIGTERM 처리)
func TestCloseSyncs(t *testing.T) {
	c := newClient(t.TempDir())
	n := mustStart(t, c)
	n.write(t, 10, 200)
	n.sync(t)
	n.write(t, 5000, 200)
	c.ops.take()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	from := time.Now()
	if err := n.close(ctx); err != nil {
		t.Fatal(err)
	}
	t.Logf("Close %v : %s", time.Since(from), c.ops.take())
	expect(t, replicaRows(t, c), 5010)
}

// E4. 강제 종료(SIGKILL) : 마지막 동기화까지만 남고, 복원한 인스턴스가 이어 쓴다.
func TestKill(t *testing.T) {
	if root := os.Getenv("LAB_CHILD_REPLICA"); root != "" {
		n := mustStart(t, newClient(root))
		n.write(t, 100, 200)
		n.sync(t)
		n.write(t, 100, 200) // 동기화하지 않음
		fmt.Println("READY")
		time.Sleep(time.Minute)
		return
	}
	c := newClient(t.TempDir())
	cmd := exec.Command(os.Args[0], "-test.run=^TestKill$")
	cmd.Env = append(os.Environ(), "LAB_CHILD_REPLICA="+c.root, "TMPDIR="+t.TempDir())
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	for s := bufio.NewScanner(out); s.Scan(); {
		if s.Text() == "READY" {
			break
		}
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	expect(t, replicaRows(t, c), 100)

	n := mustStart(t, c)
	n.write(t, 1, 200)
	n.sync(t)
	expect(t, replicaRows(t, c), 101)
	_ = n.close(context.Background())
}

// E5. 복제 실패와 지연 : 오류가 호출자에게 오고, 기한을 지키며, 복구 후 다음 동기화가 올린다.
func TestReplicaFailure(t *testing.T) {
	c := newClient(t.TempDir())
	n := mustStart(t, c)
	n.write(t, 10, 200)
	n.sync(t)

	c.failPut.Store(true)
	n.write(t, 10, 200)
	err := n.ldb.SyncAndWait(context.Background())
	t.Logf("업로드 실패 : %v", err)
	if !errors.Is(err, errInjected) {
		t.Fatal("오류가 전달되지 않음")
	}
	n.write(t, 10, 200) // 실패한 상태에서도 로컬 쓰기는 된다
	c.failPut.Store(false)
	n.sync(t)
	expect(t, replicaRows(t, c), 30)

	c.hangPut.Store(true)
	n.write(t, 10, 200)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	from := time.Now()
	err = n.ldb.SyncAndWait(ctx)
	t.Logf("업로드 멈춤, 기한 1초 : %v 뒤 %v", time.Since(from), err)
	if err == nil || time.Since(from) > 2*time.Second {
		t.Fatal("기한을 지키지 않음")
	}

	ctx2, cancel2 := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel2()
	from = time.Now()
	err = n.close(ctx2)
	t.Logf("업로드 멈춤 상태의 Close (ShutdownSyncTimeout 3초) : %v 뒤 %v", time.Since(from), err)
	if err == nil || time.Since(from) > 4*time.Second {
		t.Fatal("Close 가 기한을 지키지 않거나 실패를 알리지 않음")
	}
}

// E6. 복원 : "복제본 없음"과 "복원 실패"를 구분할 수 있다.
func TestRestoreErrors(t *testing.T) {
	ctx := context.Background()
	empty := newClient(t.TempDir())
	r := litestream.NewReplicaWithClient(nil, empty)
	opt := litestream.NewRestoreOptions()
	opt.OutputPath = filepath.Join(t.TempDir(), "a.db")
	t.Logf("빈 복제본의 Restore 오류 : %v", r.Restore(ctx, opt))

	c := newClient(t.TempDir())
	n := mustStart(t, c)
	for range 3 {
		n.write(t, 10, 200)
		n.sync(t)
	}
	_ = n.close(ctx)

	c.failList.Store(true)
	found, err := restore(ctx, c, filepath.Join(t.TempDir(), "b.db"))
	t.Logf("목록 조회 실패 : found=%v err=%v", found, err)
	if err == nil {
		t.Fatal("목록 조회 실패를 복제본 없음으로 판단함")
	}
	c.failList.Store(false)

	files, _ := filepath.Glob(filepath.Join(c.root, "ltx", "0", "*.ltx"))
	if len(files) < 3 {
		t.Fatalf("L0 파일 %d개", len(files))
	}
	damage := func(name string, fn func(path string) error) {
		path := files[len(files)/2]
		orig, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := fn(path); err != nil {
			t.Fatal(err)
		}
		found, err := restore(ctx, c, filepath.Join(t.TempDir(), "c.db"))
		t.Logf("%s : found=%v err=%v", name, found, err)
		if err == nil {
			t.Errorf("%s : 오류 없이 지나감", name)
		}
		if err := os.WriteFile(path, orig, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	damage("중간 파일 삭제", os.Remove)
	damage("중간 파일 잘림", func(p string) error { return os.Truncate(p, 50) })
}

// E7. 작업 횟수와 정리(압축, 스냅샷, 보관) : 배경 작업 없이 직접 호출한다.
func TestMaintenance(t *testing.T) {
	ctx := context.Background()
	c := newClient(t.TempDir())
	n := mustStart(t, c)
	n.write(t, 1000, 200)
	n.sync(t)
	rows := 1000
	for range 100 {
		n.write(t, 10, 200)
		rows += 10
		n.sync(t)
	}
	t.Logf("동기화 101회 : %s", c.ops.take())

	count := func(label string) {
		c.ops.take()
		from := time.Now()
		expect(t, replicaRows(t, c), rows)
		t.Logf("%s 복원 %v : %s", label, time.Since(from), c.ops.take())
	}
	count("압축 전")

	n.ldb.L0Retention = time.Nanosecond
	from := time.Now()
	if _, err := n.ldb.Compact(ctx, 1); err != nil {
		t.Fatal(err)
	}
	t.Logf("Compact(L1) %v : %s", time.Since(from), c.ops.take())
	count("압축 후")

	n.write(t, 10, 200)
	rows += 10
	n.sync(t)
	c.ops.take()
	from = time.Now()
	if _, err := n.ldb.Snapshot(ctx); err != nil {
		t.Fatal(err)
	}
	t.Logf("Snapshot %v : %s", time.Since(from), c.ops.take())

	st := litestream.NewStore([]*litestream.DB{}, litestream.CompactionLevels{{Level: 0}, {Level: 1, Interval: time.Hour}})
	st.SnapshotRetention = time.Nanosecond
	from = time.Now()
	if err := st.EnforceSnapshotRetention(ctx, n.ldb); err != nil {
		t.Fatal(err)
	}
	t.Logf("보관 정리 %v : %s", time.Since(from), c.ops.take())
	count("스냅샷·보관 정리 후")

	// 정리한 뒤에도 재기동해 이어 쓸 수 있다.
	_ = n.close(ctx)
	n = mustStart(t, c)
	n.write(t, 10, 200)
	rows += 10
	n.sync(t)
	expect(t, replicaRows(t, c), rows)
	_ = n.close(ctx)
}

// E8. 작성 권한 없이 두 인스턴스가 같은 복제본에 쓰면 어떻게 되는가.
func TestTwoWriters(t *testing.T) {
	for _, fenced := range []bool{false, true} {
		t.Run(fmt.Sprintf("fenced=%v", fenced), func(t *testing.T) {
			ctx := context.Background()
			c := newClient(t.TempDir())
			c.fenced = fenced
			n := mustStart(t, c)
			n.write(t, 100, 200)
			n.sync(t)
			_ = n.close(ctx)

			a, b := mustStart(t, c), mustStart(t, c)
			a.write(t, 10, 200)
			errA := a.ldb.SyncAndWait(ctx)
			b.write(t, 20, 200)
			errB := b.ldb.SyncAndWait(ctx)
			t.Logf("A(10행) 동기화 : %v", errA)
			t.Logf("B(20행) 동기화 : %v", errB)
			a.write(t, 30, 200)
			errA = a.ldb.SyncAndWait(ctx)
			t.Logf("A(30행) 다시 동기화 : %v", errA)

			path := filepath.Join(t.TempDir(), "check.db")
			if _, err := restore(ctx, c, path); err != nil {
				t.Logf("결과 : 복원 실패 : %v", err)
			} else {
				db, _ := openApp(path)
				defer db.Close()
				var check string
				var rows int
				_ = db.QueryRow(`PRAGMA integrity_check`).Scan(&check)
				err := db.QueryRow(`SELECT count(*) FROM hit`).Scan(&rows)
				t.Logf("결과 : 행 %d (A 만 반영이면 140, B 만이면 120), integrity=%s err=%v", rows, check, err)
			}
			_ = a.close(ctx)
			_ = b.close(ctx)
		})
	}
}
