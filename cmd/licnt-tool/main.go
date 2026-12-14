// Command licnt-tool 은 licnt 의 운영 도구이다.
//
//	licnt-tool hash-password                                       관리자 비밀번호의 해시를 만든다 (ADMIN_PASSWORD_HASH)
//	licnt-tool restore --replica <url> --out <파일> [--at <시각>]  복제본의 한 시점을 파일로 복원한다
//	licnt-tool publish --db <파일> --replica <url>                 DB 파일을 비어 있는 새 복제본 위치에 올린다
//	licnt-tool archive list --archive <url>                        월별 보관 파일이 있는 달을 보여 준다
//	licnt-tool archive get --archive <url> --month <YYYY-MM> --out <파일>   보관 파일을 내려받는다
package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/term"

	"github.com/gtcheols/rcnd-licnt/internal/service/auth"
)

const usage = `usage:
  licnt-tool hash-password    (비밀번호는 터미널에서 묻거나 표준 입력의 첫 줄로 받는다)
  licnt-tool restore --replica <url> --out <파일> [--at <RFC3339 시각>]
  licnt-tool publish --db <파일> --replica <url>
  licnt-tool archive list (--archive <url> | --replica <url>)
  licnt-tool archive get (--archive <url> | --replica <url>) --month <YYYY-MM> --out <파일>`

func main() {
	var cmd string
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch {
	case cmd == "hash-password" && len(os.Args) == 2:
		err = hashPassword(os.Stdin, os.Stdout, os.Stderr)
	case cmd == "restore":
		err = restore(context.Background(), os.Args[2:], os.Stderr)
	case cmd == "publish":
		err = publish(context.Background(), os.Args[2:], os.Stderr)
	case cmd == "archive":
		err = archiveCmd(context.Background(), os.Args[2:], os.Stdout, os.Stderr)
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "licnt-tool:", err)
		os.Exit(1)
	}
}

// hashPassword 는 비밀번호를 읽어 해시를 out 에 쓴다. 안내는 msg 에만 쓴다. (out 을 파일이나 파이프로 받을 수 있게)
// 비밀번호를 명령줄 인자로 받지 않는다. (셸 기록과 프로세스 목록에 남음)
func hashPassword(in *os.File, out, msg io.Writer) error {
	password, err := readPassword(in, msg)
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, hash)
	return err
}

func readPassword(in *os.File, msg io.Writer) ([]byte, error) {
	fd := int(in.Fd())
	if !term.IsTerminal(fd) {
		line, err := bufio.NewReader(in).ReadBytes('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		return bytes.TrimRight(line, "\r\n"), nil
	}
	ask := func(prompt string) ([]byte, error) {
		fmt.Fprint(msg, prompt)
		defer fmt.Fprintln(msg)
		return term.ReadPassword(fd)
	}
	first, err := ask("비밀번호: ")
	if err != nil {
		return nil, err
	}
	second, err := ask("한 번 더: ")
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(first, second) {
		return nil, errors.New("두 입력이 다릅니다")
	}
	return first, nil
}
