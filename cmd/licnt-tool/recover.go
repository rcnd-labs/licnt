package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/gtcheols/rcnd-licnt/internal/repository/replica/litestream"
)

// restore 는 복제본의 한 시점을 별도 파일로 복원한다. 복제본은 바꾸지 않는다.
func restore(ctx context.Context, args []string, msg io.Writer) error {
	f := flag.NewFlagSet("restore", flag.ContinueOnError)
	f.SetOutput(msg)
	url := f.String("replica", "", "복제본 위치 (gs://버킷/경로 또는 file:///디렉터리)")
	out := f.String("out", "", "복원할 새 파일")
	at := f.String("at", "", "시점 (RFC3339, 예 2026-12-08T15:00:00+09:00). 비우면 마지막")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *url == "" || *out == "" || f.NArg() > 0 {
		return errors.New("--replica 와 --out 이 필요합니다")
	}
	var when time.Time
	if *at != "" {
		var err error
		if when, err = time.Parse(time.RFC3339, *at); err != nil {
			return fmt.Errorf("--at: %w", err)
		}
	}
	if err := litestream.RestoreAt(ctx, *url, *out, when); err != nil {
		return err
	}
	info, err := os.Stat(*out)
	if err != nil {
		return err
	}
	fmt.Fprintf(msg, "복원했습니다: %s (%d 바이트)\n", *out, info.Size())
	return nil
}

// publish 는 DB 파일을 비어 있는 새 복제본 위치에 올린다.
func publish(ctx context.Context, args []string, msg io.Writer) error {
	f := flag.NewFlagSet("publish", flag.ContinueOnError)
	f.SetOutput(msg)
	db := f.String("db", "", "올릴 DB 파일")
	url := f.String("replica", "", "비어 있는 새 복제본 위치")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *db == "" || *url == "" || f.NArg() > 0 {
		return errors.New("--db 와 --replica 가 필요합니다")
	}
	if err := litestream.Publish(ctx, *db, *url); err != nil {
		return err
	}
	fmt.Fprintf(msg, "올렸습니다: %s\n", *url)
	return nil
}
