package litestream

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"sync/atomic"
	"testing"
	"time"

	ls "github.com/benbjohnson/litestream"
	"github.com/benbjohnson/litestream/file"
	"github.com/rcnd-labs/rcnd-common/clocks"
	"github.com/superfly/ltx"
	_ "modernc.org/sqlite"
)

func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	os.Exit(m.Run())
}

// counting 은 복제본의 읽기와 쓰기 횟수를 센다.
type counting struct {
	ls.ReplicaClient
	gets, puts atomic.Int64
}

func (c *counting) OpenLTXFile(ctx context.Context, level int, lo, hi ltx.TXID, off, size int64) (io.ReadCloser, error) {
	c.gets.Add(1)
	return c.ReplicaClient.OpenLTXFile(ctx, level, lo, hi, off, size)
}

func (c *counting) WriteLTXFile(ctx context.Context, level int, lo, hi ltx.TXID, r io.Reader) (*ltx.FileInfo, error) {
	c.puts.Add(1)
	return c.ReplicaClient.WriteLTXFile(ctx, level, lo, hi, r)
}

// node 는 복제 하나와 그 DB 를 연 앱 연결이다.
type node struct {
	t    *testing.T
	rep  *Replicator
	path string
	app  *sql.DB
}

func newRep(t *testing.T, dir string, mod func(*Options)) (*Replicator, *counting) {
	t.Helper()
	cl := &counting{ReplicaClient: file.NewReplicaClient(dir)}
	opts := Options{URL: dir, Client: cl, ShutdownSyncTimeout: time.Second}
	if mod != nil {
		mod(&opts)
	}
	r, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	return r, cl
}

func openApp(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(wal)&_pragma=synchronous(normal)&_pragma=wal_autocheckpoint(0)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS t (id INTEGER PRIMARY KEY, v TEXT)`); err != nil {
		t.Fatal(err)
	}
	return db
}

func start(t *testing.T, r *Replicator) *node {
	t.Helper()
	ctx := context.Background()
	n := &node{t: t, rep: r, path: filepath.Join(t.TempDir(), "x.db")}
	if _, err := r.Restore(ctx, n.path); err != nil {
		t.Fatal(err)
	}
	n.app = openApp(t, n.path)
	if err := r.Start(ctx, n.path); err != nil {
		t.Fatal(err)
	}
	return n
}

func (n *node) write(rows int) {
	n.t.Helper()
	for range rows {
		if _, err := n.app.Exec(`INSERT INTO t (v) VALUES ('x')`); err != nil {
			n.t.Fatal(err)
		}
	}
}

func (n *node) sync() {
	n.t.Helper()
	if err := n.rep.Sync(context.Background()); err != nil {
		n.t.Fatalf("Sync: %v", err)
	}
}

func (n *node) close(flush bool) {
	n.t.Helper()
	_ = n.app.Close()
	if err := n.rep.Close(context.Background(), flush); err != nil {
		n.t.Fatalf("Close: %v", err)
	}
}

// rows 는 복제본을 새로 복원해 행 수를 센다.
func rows(t *testing.T, dir string) int {
	t.Helper()
	r, _ := newRep(t, dir, nil)
	path := filepath.Join(t.TempDir(), "check.db")
	res, err := r.Restore(context.Background(), path)
	if err != nil || !res.Found {
		t.Fatalf("restore: found=%v err=%v", res.Found, err)
	}
	db := openApp(t, path)
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM t`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRestoreEmptyReplica(t *testing.T) {
	r, _ := newRep(t, t.TempDir(), nil)
	res, err := r.Restore(context.Background(), filepath.Join(t.TempDir(), "x.db"))
	if err != nil || res.Found {
		t.Fatalf("빈 복제본: found=%v err=%v, want 오류 없는 Found=false", res.Found, err)
	}
}

func TestSyncCloseRestore(t *testing.T) {
	dir := t.TempDir()
	r, _ := newRep(t, dir, nil)
	n := start(t, r)
	n.write(50)
	n.sync()
	n.write(20)
	n.close(true) // 마지막 동기화가 나머지를 올린다
	if got := rows(t, dir); got != 70 {
		t.Fatalf("복제본의 행 수 = %d, want 70", got)
	}
	// 다시 시작해 이어 쓸 수 있다.
	r2, _ := newRep(t, dir, nil)
	n2 := start(t, r2)
	n2.write(5)
	n2.sync()
	n2.close(true)
	if got := rows(t, dir); got != 75 {
		t.Fatalf("이어 쓴 뒤 행 수 = %d, want 75", got)
	}
}

// 앞쪽 파일이 사라진 복제본은 "복제본 없음"이 아니다. 빈 DB 로 시작하면 기존 데이터를 덮는다. (NFR-R3)
func TestRestoreFailsWhenReplicaIsDamaged(t *testing.T) {
	dir := t.TempDir()
	r, _ := newRep(t, dir, nil)
	n := start(t, r)
	for range 4 {
		n.write(10)
		n.sync()
	}
	n.close(true)
	files, _ := filepath.Glob(filepath.Join(dir, "ltx", "0", "*.ltx"))
	sort.Strings(files)
	if err := os.Remove(files[0]); err != nil {
		t.Fatal(err)
	}
	r2, _ := newRep(t, dir, nil)
	res, err := r2.Restore(context.Background(), filepath.Join(t.TempDir(), "x.db"))
	if err == nil {
		t.Fatalf("손상된 복제본을 복원했다: found=%v", res.Found)
	}
}

func TestChanged(t *testing.T) {
	dir := t.TempDir()
	a, _ := newRep(t, dir, nil)
	na := start(t, a) // 빈 복제본에서 시작
	if changed, err := a.Changed(context.Background()); err != nil || changed {
		t.Fatalf("아직 아무도 쓰지 않았다: changed=%v err=%v", changed, err)
	}
	b, _ := newRep(t, dir, nil)
	nb := start(t, b)
	nb.write(3)
	nb.sync()
	if changed, err := a.Changed(context.Background()); err != nil || !changed {
		t.Fatalf("다른 인스턴스가 올렸다: changed=%v err=%v", changed, err)
	}
	nb.close(true)
	na.close(false)
	// 지금 복원한 인스턴스는 바뀌지 않았다고 본다.
	c, _ := newRep(t, dir, nil)
	nc := start(t, c)
	defer nc.close(false)
	if changed, err := c.Changed(context.Background()); err != nil || changed {
		t.Fatalf("방금 복원했다: changed=%v err=%v", changed, err)
	}
}

// 작성 권한이 없는 인스턴스의 DB 를 닫을 때 복제본에 쓰지 않는다.
func TestCloseWithoutFlushWritesNothing(t *testing.T) {
	dir := t.TempDir()
	r, cl := newRep(t, dir, nil)
	n := start(t, r)
	n.write(10)
	n.sync()
	puts := cl.puts.Load()
	n.write(100) // 동기화하지 않은 변경
	n.close(false)
	if got := cl.puts.Load(); got != puts {
		t.Fatalf("flush=false 인데 복제본에 %d 번 썼다", got-puts)
	}
	if got := rows(t, dir); got != 10 {
		t.Fatalf("복제본의 행 수 = %d, want 10", got)
	}
}

// 복원만 하고 바꾼 것이 없으면 종료해도 올리지 않는다. 호출하는 쪽(repository)이 복제할 변경이 없을 때
// flush=false 로 닫는다. (flush=true 로 닫으면 Litestream 0.5.20 부터는 동기화한 적 없는 DB 를 통째로 올린다)
func TestNothingToReplicateMeansNoUpload(t *testing.T) {
	dir := t.TempDir()
	r, _ := newRep(t, dir, nil)
	n := start(t, r)
	n.write(10)
	n.sync()
	n.close(true)
	r2, cl2 := newRep(t, dir, nil)
	n2 := start(t, r2)
	puts := cl2.puts.Load()
	n2.close(false)
	if cl2.puts.Load() != puts {
		t.Fatal("바꾼 것이 없는데 종료할 때 올렸다")
	}
}

func TestMaintainCompactsAndKeepsData(t *testing.T) {
	dir := t.TempDir()
	clk := clocks.NewFakeClock(time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC))
	r, _ := newRep(t, dir, func(o *Options) {
		o.Clock = clk
		o.L0Retention = time.Nanosecond
		o.Retention = time.Nanosecond
	})
	n := start(t, r)
	for range 40 {
		n.write(5)
		n.sync()
	}
	_, before := newRep(t, dir, nil)
	rr, _ := newRep(t, dir, func(o *Options) { o.Client = before })
	if _, err := rr.Restore(context.Background(), filepath.Join(t.TempDir(), "a.db")); err != nil {
		t.Fatal(err)
	}
	getsBefore := before.gets.Load()

	if err := r.Maintain(context.Background()); err != nil {
		t.Fatalf("Maintain: %v", err)
	}
	n.close(true)

	if got := rows(t, dir); got != 200 {
		t.Fatalf("정리 뒤 복제본의 행 수 = %d, want 200", got)
	}
	_, after := newRep(t, dir, nil)
	r3, _ := newRep(t, dir, func(o *Options) { o.Client = after })
	if _, err := r3.Restore(context.Background(), filepath.Join(t.TempDir(), "b.db")); err != nil {
		t.Fatal(err)
	}
	if after.gets.Load() >= getsBefore {
		t.Fatalf("압축 뒤 복원이 읽은 파일 수 %d 가 압축 전 %d 보다 적어야 한다", after.gets.Load(), getsBefore)
	}
}

// 내가 올린 변경은 "다른 인스턴스의 변경"이 아니다. (권한을 다시 얻을 때마다 복원하지 않게 함)
// 다른 인스턴스가 올린 것은 변경으로 본다.
func TestChangedIgnoresOwnSync(t *testing.T) {
	dir := t.TempDir()
	changed := func(r *Replicator) bool {
		t.Helper()
		c, err := r.Changed(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return c
	}

	ra, _ := newRep(t, dir, nil)
	a := start(t, ra)
	for range 3 {
		a.write(10)
		a.sync()
		if changed(ra) {
			t.Fatal("내 변경을 다른 인스턴스의 것으로 봤다")
		}
	}

	rb, _ := newRep(t, dir, nil)
	b := start(t, rb)
	b.write(10)
	b.sync()
	if !changed(ra) {
		t.Fatal("다른 인스턴스의 변경을 알아채지 못했다")
	}
	a.close(false)
	b.close(false)
}
