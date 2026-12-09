package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"slices"
	"time"

	"github.com/rcnd-labs/rcnd-common/clocks"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store/sqlite"
	"github.com/gtcheols/rcnd-licnt/internal/service/hit"
)

// 가상 데이터의 가정. 방문 시각은 고르게 흩어 행 수가 적게 나오지 않게 한다.
const (
	seedReferrers = 50
	seedCampaigns = 10
	seedVisitors  = 20000
	seedFlush     = 500
)

var (
	seedUA = []string{
		"Mozilla/5.0 (Windows NT 10.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.0 Safari/605.1.15",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 19_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 Safari/604.1",
		"Mozilla/5.0 (Linux; Android 15) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Mobile Safari/537.36",
		"Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0",
	}
	seedLanguages = []string{"ko", "en", "ja", "zh", "de", "fr", "es", "pt", "ru", "vi"}
	seedWidths    = []int{390, 820, 1440}
)

// fileRepo 는 복제 없이 DB 파일에 바로 읽고 쓴다.
type fileRepo struct {
	st    *sqlite.Store
	times *[]time.Duration // 쓰기(플러시)의 소요 시간
}

func (r fileRepo) Read(ctx context.Context, fn func(context.Context, store.Reader) error) error {
	return fn(ctx, r.st.Reader())
}

func (r fileRepo) Write(ctx context.Context, fn func(context.Context, store.Tx) error) error {
	began := time.Now()
	_, err := r.st.RunTx(ctx, fn)
	*r.times = append(*r.times, time.Since(began))
	return err
}

// seed 는 제품의 집계 코드(hit.Recorder)에 과거 시각의 히트를 넣어 DB 를 만든다.
func seed(ctx context.Context, args []string, out io.Writer) (err error) {
	f := flag.NewFlagSet("seed", flag.ContinueOnError)
	path := f.String("db", "", "만들 DB 파일")
	sites := f.Int("sites", 10, "사이트 수")
	monthly := f.Int("pv", 100_000, "모든 사이트를 합한 월 페이지뷰")
	months := f.Int("months", 24, "개월 수 (한 달은 365/12 일)")
	paths := f.Int("paths", 300, "사이트마다의 경로 수")
	detail := f.Int("detail-days", hit.DefaultDetailDays, "상세 보관 일수")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *path == "" || *sites < 1 || *monthly < 1 || *months < 1 || *paths < 2 {
		return errors.New("--db 와 양수 값이 필요합니다")
	}
	if _, err := os.Stat(*path); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s 가 이미 있거나 확인할 수 없습니다", *path)
	}
	st, err := sqlite.Open(ctx, *path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, st.Close()) }()

	span := time.Duration(*months) * 365 * 24 * time.Hour / 12
	start := time.Now().Add(-span)
	var times []time.Duration
	repo := fileRepo{st, &times}
	list := make([]model.Site, *sites)
	for i := range list {
		list[i] = model.Site{
			SiteID: fmt.Sprintf("load%02d", i), SiteCode: fmt.Sprintf("loadcode%02d", i),
			Name: fmt.Sprintf("load %d", i), Domain: "load.example", Timezone: "Asia/Seoul",
			RetentionDays: 3650, CreatedAt: start.UTC().Truncate(time.Second),
		}
	}
	const token = "licnt_load_test_only" // 가상 데이터 전용. 첫 사이트를 조회한다
	err = repo.Write(ctx, func(ctx context.Context, tx store.Tx) error {
		for _, s := range list {
			if err := tx.UpsertSite(ctx, s); err != nil {
				return err
			}
		}
		return tx.InsertToken(ctx, model.Token{
			TokenID: "loadtoken", SiteID: list[0].SiteID, Name: "load", Hash: model.HashToken(token), CreatedAt: start.UTC(),
		})
	})
	if err != nil {
		return err
	}

	clk := clocks.NewFakeClock(start)
	rec := hit.New(repo, hit.Options{Clock: clk, FlushInterval: 1000 * time.Hour, FlushMaxHits: seedFlush, DetailRetentionDays: *detail})
	total := *monthly * *months
	step := span / time.Duration(total)
	r := rand.New(rand.NewPCG(1, 2)) // 같은 인자면 같은 분포
	pathZipf := rand.NewZipf(r, 1.1, 1, uint64(*paths-1))
	refZipf := rand.NewZipf(r, 1.2, 1, seedReferrers-1)
	began := time.Now()
	for i := range total {
		clk.Advance(step)
		visitor := r.IntN(seedVisitors)
		req := model.HitReq{
			SiteCode:       list[r.IntN(len(list))].SiteCode,
			Path:           fmt.Sprintf("/posts/2026/some-article-title-%04d", pathZipf.Uint64()),
			UserAgent:      model.Private(seedUA[r.IntN(len(seedUA))]),
			IP:             model.Private(fmt.Sprintf("10.%d.%d.1", visitor/250, visitor%250)),
			AcceptLanguage: seedLanguages[r.IntN(len(seedLanguages))],
			ScreenWidth:    seedWidths[r.IntN(len(seedWidths))],
		}
		if n := refZipf.Uint64(); n > 0 { // 0 은 직접 방문
			req.Referrer = fmt.Sprintf("https://ref%02d.example/", n)
		}
		if r.IntN(100) < 3 {
			req.Query = fmt.Sprintf("utm_campaign=c%d", r.IntN(seedCampaigns))
		}
		if err := rec.Record(ctx, req); err != nil {
			return err
		}
		if (i+1)%(total/10+1) == 0 {
			fmt.Fprintf(out, "%d%% (%s)\n", (i+1)*100/total, time.Since(began).Round(time.Second))
		}
	}
	if err := rec.Close(ctx); err != nil {
		return err
	}
	slices.Sort(times)
	fmt.Fprintf(out, "플러시 %d회 p50 %s, p95 %s, p99 %s, 최대 %s\n", len(times),
		times[len(times)/2], times[len(times)*95/100], times[len(times)*99/100], times[len(times)-1])
	fmt.Fprintf(out, "페이지뷰 %d, 사이트 %d, %d개월, %s. 조회 대상 site-id=%s site-code=%s LICNT_TOKEN=%s\n",
		total, *sites, *months, time.Since(began).Round(time.Second), list[0].SiteID, list[0].SiteCode, token)
	return nil
}
