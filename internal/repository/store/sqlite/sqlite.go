// Package sqlite 는 store 인터페이스의 SQLite 구현이다. SQL 은 이 패키지에만 둔다.
package sqlite

import (
	"context"
	"fmt"
	"strings"

	"github.com/rcnd-labs/rcnd-common/dbs"
	_ "modernc.org/sqlite" // SQLite 드라이버 (cgo 없음)

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

const maxOpenConns = 8

// Store 는 SQLite 파일 하나를 연 store.Store 이다.
type Store struct {
	db *dbs.DB
	q  *queries
}

var _ store.Store = (*Store)(nil)

// dsn 은 DB 파일을 여는 연결 문자열이다. checkpoint 는 Litestream 이 맡으므로 자동 checkpoint 를 끈다.
func dsn(path string) string {
	esc := strings.NewReplacer("%", "%25", "?", "%3F", "#", "%23").Replace(path)
	return "file:" + esc +
		"?_pragma=busy_timeout(5000)&_pragma=journal_mode(wal)&_pragma=synchronous(normal)" +
		"&_pragma=foreign_keys(1)&_pragma=wal_autocheckpoint(0)"
}

// Open 은 DB 파일을 열고 스키마를 최신으로 맞춘다. DB 의 스키마가 이 바이너리가 아는 것보다 새로우면 오류이다.
func Open(ctx context.Context, path string) (*Store, error) {
	db, err := dbs.Open(dbs.Config{Type: "sqlite", DSN: dsn(path), MaxOpenConns: maxOpenConns}, dbs.WithLogParams(false))
	if err != nil {
		return nil, fmt.Errorf("sqlite: open: %w", err)
	}
	if err := db.Ping(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite: ping: %w", err)
	}
	if err := migrate(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db, q: &queries{db: db}}, nil
}

// Reader 는 쓰기 메서드가 없는 읽기 전용 접근을 돌려준다.
func (s *Store) Reader() store.Reader { return s.q }

// RunTx 는 fn 을 트랜잭션으로 실행한다.
func (s *Store) RunTx(ctx context.Context, fn func(ctx context.Context, tx store.Tx) error) (bool, error) {
	changed := false
	err := dbs.RunTx(ctx, s.db, func(ctx context.Context) error {
		q := &queries{db: s.db, dic: newDicCache()} // 사전 캐시는 트랜잭션마다 새로 둔다
		before, err := q.totalChanges(ctx)
		if err != nil {
			return err
		}
		if err := fn(ctx, q); err != nil {
			return err
		}
		after, err := q.totalChanges(ctx)
		if err != nil {
			return err
		}
		changed = after != before
		return nil
	})
	if err != nil {
		return false, err
	}
	return changed, nil
}

// Ping 은 DB 에 접근할 수 있는지 확인한다.
func (s *Store) Ping(ctx context.Context) error {
	if err := s.db.Ping(ctx); err != nil {
		return model.NewError(model.CodeStoreUnavailable, "store unavailable", err)
	}
	return nil
}

// Close 는 DB 를 닫는다.
func (s *Store) Close() error { return s.db.Close() }
