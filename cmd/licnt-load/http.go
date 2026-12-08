package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const requestTimeout = 30 * time.Second

func client() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConnsPerHost = 500
	return &http.Client{Transport: t, Timeout: requestTimeout}
}

// do 는 요청 하나의 상태 코드와 걸린 시간이다. 상태 0 은 응답을 받지 못한 것이다.
func do(c *http.Client, req *http.Request) (int, time.Duration) {
	start := time.Now()
	res, err := c.Do(req)
	if err != nil {
		return 0, time.Since(start)
	}
	_, _ = io.Copy(io.Discard, res.Body)
	_ = res.Body.Close()
	return res.StatusCode, time.Since(start)
}

// hitLoad 는 응답을 기다리지 않고 정한 간격으로 보낸다. (느려져도 보내는 속도를 유지한다)
func hitLoad(ctx context.Context, args []string, out io.Writer) error {
	f := flag.NewFlagSet("hit", flag.ContinueOnError)
	base := f.String("url", "", "서비스 주소")
	code := f.String("site-code", "", "사이트 코드")
	stages := f.String("tps", "20,50,100,200", "단계별 초당 요청 수")
	duration := f.Duration("duration", 30*time.Second, "단계마다의 시간")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *base == "" || *code == "" {
		return errors.New("--url 과 --site-code 가 필요합니다")
	}
	c := client()
	for s := range strings.SplitSeq(*stages, ",") {
		tps, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || tps < 1 {
			return fmt.Errorf("--tps: %q", s)
		}
		var mu sync.Mutex
		var wg sync.WaitGroup
		var times []time.Duration
		status := map[int]int{}
		total := int(float64(tps) * duration.Seconds())
		tick := time.NewTicker(time.Second / time.Duration(tps))
		start := time.Now()
		for i := range total {
			<-tick.C
			q := url.Values{"site_code": {*code}, "path": {fmt.Sprintf("/load/%d", i%100)}}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(*base, "/")+"/count?"+q.Encode(), nil)
			if err != nil {
				return err
			}
			req.Header.Set("User-Agent", seedUA[i%len(seedUA)]) // 기본 User-Agent 는 봇으로 본다
			wg.Go(func() {
				code, took := do(c, req)
				mu.Lock()
				defer mu.Unlock()
				status[code]++
				times = append(times, took)
			})
		}
		tick.Stop()
		sent := time.Since(start)
		wg.Wait()
		var counts []string
		for _, k := range slices.Sorted(maps.Keys(status)) {
			counts = append(counts, fmt.Sprintf("%d:%d", k, status[k]))
		}
		fmt.Fprintf(out, "목표 %d TPS, 실제 %.0f TPS, 상태 %s, 왕복 %s\n",
			tps, float64(total)/sent.Seconds(), strings.Join(counts, " "), summary(times))
	}
	return nil
}

// queryLoad 는 통계 화면이 1년 기간에 부르는 API 를 차례로 되풀이한다.
func queryLoad(ctx context.Context, args []string, out io.Writer) error {
	f := flag.NewFlagSet("query", flag.ContinueOnError)
	base := f.String("url", "", "서비스 주소")
	site := f.String("site-id", "", "사이트 ID")
	repeat := f.Int("repeat", 20, "되풀이 횟수")
	if err := f.Parse(args); err != nil {
		return err
	}
	token := os.Getenv("LICNT_TOKEN")
	if *base == "" || *site == "" || token == "" {
		return errors.New("--url, --site-id, 환경변수 LICNT_TOKEN 이 필요합니다")
	}
	now := time.Now()
	period := url.Values{"from": {now.AddDate(-1, 0, 1).Format(time.DateOnly)}, "to": {now.Format(time.DateOnly)}}.Encode()
	apis := []string{"summary?", "paths?", "paths?event=true&"}
	for _, kind := range []string{"referrer", "campaign", "browser", "os", "size", "language"} {
		apis = append(apis, "dimensions/"+kind+"?")
	}
	apis = append(apis, "export?")
	c := client()
	for _, api := range apis {
		var times []time.Duration
		for range *repeat {
			u := fmt.Sprintf("%s/v1/sites/%s/%s%s", strings.TrimRight(*base, "/"), url.PathEscape(*site), api, period)
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
			if err != nil {
				return err
			}
			req.Header.Set("Authorization", "Bearer "+token)
			status, took := do(c, req)
			if status != http.StatusOK {
				return fmt.Errorf("%s: 상태 %d", api, status)
			}
			times = append(times, took)
		}
		fmt.Fprintf(out, "%-22s 왕복 %s\n", strings.TrimRight(api, "?&"), summary(times))
	}
	return nil
}

// report 는 서버의 JSON 로그에서 서버 내부 처리 시간을 모은다. 경로의 사이트 ID 는 {id} 로 묶는다.
func report(in io.Reader, out io.Writer) error {
	groups := map[string][]time.Duration{}
	s := bufio.NewScanner(in)
	s.Buffer(make([]byte, 1<<20), 1<<20)
	for s.Scan() {
		var line struct {
			Msg    string   `json:"message"`
			Method string   `json:"method"`
			Path   string   `json:"path"`
			MS     *float64 `json:"ms"`
		}
		if json.Unmarshal(s.Bytes(), &line) != nil || line.MS == nil {
			continue
		}
		key := line.Msg
		if key == "access" {
			parts := strings.Split(line.Path, "/")
			if len(parts) > 3 && parts[1] == "v1" && parts[2] == "sites" {
				parts[3] = "{id}"
			}
			key = line.Method + " " + strings.Join(parts, "/")
		}
		groups[key] = append(groups[key], time.Duration(*line.MS*float64(time.Millisecond)))
	}
	for _, k := range slices.Sorted(maps.Keys(groups)) {
		fmt.Fprintf(out, "%-40s %s\n", k, summary(groups[k]))
	}
	return s.Err()
}
