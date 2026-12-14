package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/gtcheols/rcnd-licnt/internal/repository/replica/litestream"
)

// archiveCmd 는 월별 보관 파일을 조회한다. 보관 파일은 읽기만 하고 바꾸거나 지우지 않는다.
//
//	archive list --archive <url>                      보관한 달을 보여 준다
//	archive get --archive <url> --month <YYYY-MM> --out <파일>   그 달의 보관 파일을 내려받는다
//
// --archive 대신 --replica 를 주면 복제본 위치 뒤에 "-archive" 를 붙인 위치를 쓴다.
func archiveCmd(ctx context.Context, args []string, out, msg io.Writer) error {
	if len(args) == 0 {
		return errors.New("archive list 또는 archive get 이 필요합니다")
	}
	f := flag.NewFlagSet("archive "+args[0], flag.ContinueOnError)
	f.SetOutput(msg)
	archiveURL := f.String("archive", "", "보관 위치 (gs://버킷/경로 또는 file:///디렉터리)")
	replicaURL := f.String("replica", "", "복제본 위치. --archive 를 비우면 이 위치 뒤에 -archive 를 붙여 쓴다")
	month := f.String("month", "", "내려받을 달 (YYYY-MM)")
	outFile := f.String("out", "", "내려받을 새 파일")
	if err := f.Parse(args[1:]); err != nil {
		return err
	}
	url := litestream.ArchiveURL(*archiveURL, *replicaURL)
	if url == "" || f.NArg() > 0 {
		return errors.New("--archive 또는 --replica 가 필요합니다")
	}
	a, err := litestream.NewArchive(url)
	if err != nil {
		return err
	}
	switch args[0] {
	case "list":
		months, err := a.List(ctx)
		if err != nil {
			return err
		}
		for _, m := range months {
			fmt.Fprintln(out, m)
		}
		if len(months) == 0 {
			fmt.Fprintln(msg, "보관한 달이 없습니다")
		}
		return nil
	case "get":
		if *month == "" || *outFile == "" {
			return errors.New("--month 와 --out 이 필요합니다")
		}
		if err := a.Get(ctx, *month, *outFile); err != nil {
			return err
		}
		info, err := os.Stat(*outFile)
		if err != nil {
			return err
		}
		fmt.Fprintf(msg, "내려받았습니다: %s (%d 바이트)\n", *outFile, info.Size())
		return nil
	default:
		return fmt.Errorf("알 수 없는 명령: archive %s", args[0])
	}
}
