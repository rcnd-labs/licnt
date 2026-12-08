package litestream

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

// openWAL 은 licnt 처럼 WAL 모드로 DB 를 연다.
func openWAL(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func countRows(t *testing.T, path string) int {
	t.Helper()
	var n int
	if err := openWAL(t, path).QueryRow(`SELECT count(*) FROM t`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRestoreAtAndPublish(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	url := "file://" + filepath.Join(dir, "replica")
	src := filepath.Join(dir, "src.db")
	db := openWAL(t, src)
	r, err := New(Options{URL: url})
	if err != nil {
		t.Fatal(err)
	}
	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TABLE t (n INTEGER)`)
	if err := r.Start(ctx, src); err != nil {
		t.Fatal(err)
	}
	write := func() {
		t.Helper()
		exec(`INSERT INTO t VALUES (1)`)
		if err := r.Sync(ctx); err != nil {
			t.Fatal(err)
		}
	}
	write()
	time.Sleep(50 * time.Millisecond)
	between := time.Now()
	time.Sleep(50 * time.Millisecond)
	write()
	if err := r.Close(ctx, true); err != nil {
		t.Fatal(err)
	}

	latest, past := filepath.Join(dir, "latest.db"), filepath.Join(dir, "past.db")
	if err := RestoreAt(ctx, url, latest, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if err := RestoreAt(ctx, url, past, between); err != nil {
		t.Fatal(err)
	}
	if a, b := countRows(t, latest), countRows(t, past); a != 2 || b != 1 {
		t.Fatalf("latest=%d past=%d", a, b)
	}
	if err := RestoreAt(ctx, url, past, time.Time{}); err == nil {
		t.Error("있는 파일을 덮어썼다")
	}

	next := "file://" + filepath.Join(dir, "next")
	if err := Publish(ctx, past, next); err != nil {
		t.Fatal(err)
	}
	again := filepath.Join(dir, "again.db")
	if err := RestoreAt(ctx, next, again, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, again); n != 1 {
		t.Errorf("올린 복제본의 행 = %d", n)
	}
	if err := Publish(ctx, latest, next); err == nil {
		t.Error("비어 있지 않은 위치에 올렸다")
	}
}
