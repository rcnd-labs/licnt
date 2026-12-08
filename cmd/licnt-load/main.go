// Command licnt-load 는 성능 확인 도구이다. 운영 서비스에는 쓰지 않는다.
//
//	licnt-load seed  --db <새 파일>                        기준 부하의 가상 집계를 만든다
//	licnt-load hit   --url <주소> --site-code <코드>       단계별 TPS 로 수집 요청을 보낸다
//	licnt-load query --url <주소> --site-id <ID>           1년 기간의 대시보드 API 를 되풀이한다 (환경변수 LICNT_TOKEN)
//	licnt-load report < 서버 JSON 로그                     경로별 처리 시간과 플러시 시간의 분포를 낸다
package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"time"
)

const usage = "usage: licnt-load seed|hit|query|report [flags]"

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, args := context.Background(), os.Args[2:]
	var err error
	switch os.Args[1] {
	case "seed":
		err = seed(ctx, args, os.Stdout)
	case "hit":
		err = hitLoad(ctx, args, os.Stdout)
	case "query":
		err = queryLoad(ctx, args, os.Stdout)
	case "report":
		err = report(os.Stdin, os.Stdout)
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "licnt-load:", err)
		os.Exit(1)
	}
}

// percentile 은 정렬한 값의 p 분위(최근접 순위)이다.
func percentile(sorted []time.Duration, p int) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	return sorted[max((len(sorted)*p+99)/100-1, 0)]
}

func summary(values []time.Duration) string {
	slices.Sort(values)
	ms := func(p int) float64 { return float64(percentile(values, p).Microseconds()) / 1000 }
	return fmt.Sprintf("n=%d p50=%.1fms p95=%.1fms p99=%.1fms max=%.1fms", len(values), ms(50), ms(95), ms(99), ms(100))
}
