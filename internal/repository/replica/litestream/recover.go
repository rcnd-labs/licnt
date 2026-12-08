package litestream

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	ls "github.com/benbjohnson/litestream"
)

// RestoreAt 은 복제본의 at 시점(0 이면 마지막)을 out 파일로 복원한다. 복제본에는 아무것도 쓰지 않는다.
// out 이 이미 있으면 덮어쓰지 않는다.
func RestoreAt(ctx context.Context, url, out string, at time.Time) error {
	if _, err := os.Stat(out); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("litestream: %s already exists or cannot be checked", out)
	}
	r, err := New(Options{URL: url})
	if err != nil {
		return err
	}
	first, last, err := r.replica(nil).TimeBounds(ctx)
	if err != nil {
		return fmt.Errorf("litestream: list replica: %w", err)
	}
	if first.IsZero() {
		return errors.New("litestream: replica is empty")
	}
	opt := ls.NewRestoreOptions()
	opt.OutputPath = out
	opt.Timestamp = at
	if err := r.replica(nil).Restore(ctx, opt); err != nil {
		return fmt.Errorf("litestream: restore (restorable %s ~ %s): %w", first.Format(time.RFC3339), last.Format(time.RFC3339), err)
	}
	return nil
}

// Publish 는 DB 파일을 비어 있는 복제본 위치에 올린다. (복원한 DB 로 서비스를 다시 시작할 때)
// 이미 파일이 있는 위치에는 쓰지 않는다. dbPath 는 바꾸지 않고 임시 사본으로 올린다.
func Publish(ctx context.Context, dbPath, url string) (err error) {
	r, err := New(Options{URL: url})
	if err != nil {
		return err
	}
	exist, err := r.hasFiles(ctx)
	if err != nil {
		return fmt.Errorf("litestream: list replica: %w", err)
	}
	if exist {
		return errors.New("litestream: destination is not empty")
	}
	dir, err := os.MkdirTemp("", "licnt-publish-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	copied := filepath.Join(dir, "licnt.db")
	if err := copyFile(dbPath, copied); err != nil {
		return err
	}
	if err := r.Start(ctx, copied); err != nil {
		return err
	}
	if err := r.Sync(ctx); err != nil {
		return errors.Join(fmt.Errorf("litestream: upload: %w", err), r.Close(ctx, false))
	}
	return r.Close(ctx, true)
}

func copyFile(from, to string) (err error) {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	_, err = io.Copy(out, in)
	return err
}
