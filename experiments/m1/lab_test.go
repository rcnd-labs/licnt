// M1 저장 구조 선행 실험 : Litestream 을 라이브러리로 내장해, 배경 고루틴 없이
// 요청 안에서만 복원·동기화·정리를 할 수 있는지 파일 복제본으로 확인한다.
// 실험 코드이며 제품 코드로 옮기지 않는다.
package m1

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/benbjohnson/litestream"
	"github.com/benbjohnson/litestream/file"
	"github.com/superfly/ltx"
	_ "modernc.org/sqlite"
)

func TestMain(m *testing.M) {
	if os.Getenv("LAB_VERBOSE") == "" {
		slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	}
	os.Exit(m.Run())
}

// ---- 작업 횟수를 세고 장애를 넣는 복제 클라이언트

type ops struct{ list, get, put, del, putBytes atomic.Int64 }

func (o *ops) take() string {
	return fmt.Sprintf("list=%d get=%d put=%d delete호출=%d put바이트=%d",
		o.list.Swap(0), o.get.Swap(0), o.put.Swap(0), o.del.Swap(0), o.putBytes.Swap(0))
}

type client struct {
	litestream.ReplicaClient
	root     string
	ops      ops
	failPut  atomic.Bool
	hangPut  atomic.Bool
	failList atomic.Bool
	fenced   bool // 이미 있는 LTX 파일은 덮어쓰지 않는다 (create-only 조건부 쓰기 흉내)
}

var (
	errInjected = errors.New("주입한 장애")
	errFenced   = errors.New("이미 있는 LTX 파일")
)

func newClient(root string) *client {
	return &client{ReplicaClient: file.NewReplicaClient(root), root: root}
}

func (c *client) LTXFiles(ctx context.Context, level int, seek ltx.TXID, useMeta bool) (ltx.FileIterator, error) {
	c.ops.list.Add(1)
	if c.failList.Load() {
		return nil, errInjected
	}
	return c.ReplicaClient.LTXFiles(ctx, level, seek, useMeta)
}

func (c *client) OpenLTXFile(ctx context.Context, level int, lo, hi ltx.TXID, off, size int64) (io.ReadCloser, error) {
	c.ops.get.Add(1)
	return c.ReplicaClient.OpenLTXFile(ctx, level, lo, hi, off, size)
}

func (c *client) WriteLTXFile(ctx context.Context, level int, lo, hi ltx.TXID, r io.Reader) (*ltx.FileInfo, error) {
	c.ops.put.Add(1)
	if c.failPut.Load() {
		return nil, errInjected
	}
	if c.hangPut.Load() {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if c.fenced {
		if _, err := os.Stat(litestream.LTXFilePath(c.root, level, lo, hi)); err == nil {
			return nil, errFenced
		}
	}
	info, err := c.ReplicaClient.WriteLTXFile(ctx, level, lo, hi, r)
	if err == nil {
		c.ops.putBytes.Add(info.Size)
	}
	return info, err
}

func (c *client) DeleteLTXFiles(ctx context.Context, a []*ltx.FileInfo) error {
	c.ops.del.Add(1)
	return c.ReplicaClient.DeleteLTXFiles(ctx, a)
}

// ---- 인스턴스 하나 : 복원 → 앱 DB → Litestream (배경 작업 없음)

type node struct {
	path string
	app  *sql.DB
	ldb  *litestream.DB
}

// restore 는 복제본이 없으면 found=false 를 돌려준다.
func restore(ctx context.Context, c litestream.ReplicaClient, path string) (found bool, err error) {
	r := litestream.NewReplicaWithClient(nil, c)
	opt := litestream.NewRestoreOptions()
	opt.OutputPath = path
	err = r.Restore(ctx, opt)
	if errors.Is(err, litestream.ErrTxNotAvailable) || errors.Is(err, litestream.ErrNoSnapshots) {
		return false, nil
	}
	return err == nil, err
}

func openApp(path string) (*sql.DB, error) {
	return sql.Open("sqlite", "file:"+path+
		"?_pragma=busy_timeout(5000)&_pragma=journal_mode(wal)&_pragma=synchronous(normal)&_pragma=wal_autocheckpoint(0)")
}

func start(ctx context.Context, dir string, c *client) (*node, error) {
	n := &node{path: filepath.Join(dir, "licnt.db")}
	if _, err := restore(ctx, c, n.path); err != nil {
		return nil, fmt.Errorf("restore: %w", err)
	}
	var err error
	if n.app, err = openApp(n.path); err != nil {
		return nil, err
	}
	if _, err = n.app.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS hit(id INTEGER PRIMARY KEY, body BLOB)`); err != nil {
		return nil, err
	}
	n.ldb = litestream.NewDB(n.path)
	n.ldb.MonitorInterval = 0 // 배경 동기화 끔
	n.ldb.ShutdownSyncTimeout = 3 * time.Second
	rep := litestream.NewReplicaWithClient(n.ldb, c)
	rep.MonitorEnabled = false // 배경 업로드 끔
	n.ldb.Replica = rep
	if err = c.Init(ctx); err != nil {
		return nil, err
	}
	return n, n.ldb.Open()
}

func mustStart(t testing.TB, c *client) *node {
	t.Helper()
	n, err := start(context.Background(), t.TempDir(), c)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func (n *node) write(t testing.TB, rows, size int) {
	t.Helper()
	tx, err := n.app.Begin()
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, size)
	for range rows {
		rand.Read(b)
		if _, err := tx.Exec(`INSERT INTO hit(body) VALUES(?)`, b); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func (n *node) sync(t testing.TB) time.Duration {
	t.Helper()
	from := time.Now()
	if err := n.ldb.SyncAndWait(context.Background()); err != nil {
		t.Fatalf("SyncAndWait: %v", err)
	}
	return time.Since(from)
}

func (n *node) close(ctx context.Context) error {
	err := n.ldb.Close(ctx)
	return errors.Join(err, n.app.Close())
}

func (n *node) txid(t testing.TB) ltx.TXID {
	t.Helper()
	pos, err := n.ldb.Pos()
	if err != nil {
		t.Fatal(err)
	}
	return pos.TXID
}

// replicaRows 는 복제본을 새 디렉터리에 복원해 행 수를 세고 무결성을 검사한다.
func replicaRows(t testing.TB, c *client) int {
	t.Helper()
	path := filepath.Join(t.TempDir(), "check.db")
	found, err := restore(context.Background(), c, path)
	if err != nil || !found {
		t.Fatalf("restore: found=%v err=%v", found, err)
	}
	db, err := openApp(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var check string
	var rows int
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&check); err != nil || check != "ok" {
		t.Fatalf("integrity_check=%q err=%v", check, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM hit`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

func expect(t testing.TB, got, want int) {
	t.Helper()
	if got != want {
		t.Fatalf("복제본의 행 수 = %d, want %d", got, want)
	}
}
