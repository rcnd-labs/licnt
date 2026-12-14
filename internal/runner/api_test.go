package runner

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
	"github.com/gtcheols/rcnd-licnt/internal/service/auth"
)

type apiClient struct {
	t    *testing.T
	base string
	http *http.Client
}

// do 는 요청을 보내고 상태, 응답 헤더, JSON 본문을 돌려준다. headers 는 이름, 값의 쌍이다.
func (c *apiClient) do(method, path, body string, headers ...string) (int, http.Header, map[string]any) {
	c.t.Helper()
	req, err := http.NewRequest(method, c.base+path, strings.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 Chrome/140.0")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	var out map[string]any
	if strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") {
		if err := json.Unmarshal(raw, &out); err != nil {
			c.t.Fatalf("%s %s: %v: %s", method, path, err, raw)
		}
	}
	return res.StatusCode, res.Header, out
}

// want 는 상태가 기대와 같은지 확인하고 본문을 돌려준다.
func (c *apiClient) want(status int, method, path, body string, headers ...string) map[string]any {
	c.t.Helper()
	got, _, out := c.do(method, path, body, headers...)
	if got != status {
		c.t.Fatalf("%s %s = %d, want %d: %v", method, path, got, status, out)
	}
	return out
}

func jsonString(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const password = "correct horse"

func apiServer(t *testing.T) (*Runner, *apiClient) {
	t.Helper()
	hash, err := auth.HashPassword([]byte(password))
	if err != nil {
		t.Fatal(err)
	}
	conf := dataConf(t, t.TempDir())
	conf.AdminPasswordHash = model.Private(hash)
	conf.AdminSessionKey = model.Private(strings.Repeat("k", 32))
	conf.BaseURL = ""
	conf.CounterCacheMaxAge = time.Minute
	r, url := startData(t, conf)
	jar, _ := cookiejar.New(nil)
	return r, &apiClient{t: t, base: url, http: &http.Client{Jar: jar, Timeout: 10 * time.Second}}
}

// M5 의 확인 기준 : 로그인 → 사이트 등록 → 수집 → 통계·카운터 조회 → 설정 변경 → 삭제.
// 플러시 전(버퍼)과 후(DB)의 조회 결과가 같고, 카운터 조회는 집계를 바꾸지 않는다.
func TestAPIScenario(t *testing.T) {
	r, c := apiServer(t)

	if out := c.want(401, "GET", "/v1/admin/sites", ""); out["code"] != "UNAUTHORIZED" || out["request_id"] == "" {
		t.Fatalf("오류 본문 = %v", out)
	}
	c.want(401, "POST", "/v1/auth/login", `{"password":"wrong password"}`)
	c.want(403, "POST", "/v1/auth/login", `{"password":"`+password+`"}`, "Origin", "https://evil.example")
	status, hd, _ := c.do("POST", "/v1/auth/login", `{"password":"`+password+`"}`, "Origin", c.base)
	cookie := hd.Get("Set-Cookie")
	if status != 204 || !strings.Contains(cookie, "HttpOnly") || !strings.Contains(cookie, "SameSite=Strict") {
		t.Fatalf("login = %d, cookie = %q", status, cookie)
	}

	c.want(400, "POST", "/v1/admin/sites", `{"name":"b","domain":"https://blog.example.com","timezone":"Asia/Seoul"}`)
	c.want(400, "POST", "/v1/admin/sites", `{"name":"b","domain":"blog.example.com","timezone":"Mars/Base"}`)
	c.want(400, "POST", "/v1/admin/sites", `{"nmae":"b"}`)
	site := c.want(201, "POST", "/v1/admin/sites", `{"name":"Blog","domain":"Blog.Example.com","timezone":"Asia/Seoul"}`)
	id, code := site["site_id"].(string), site["site_code"].(string)
	if site["domain"] != "blog.example.com" || site["counter_enabled"] != false || site["retention_days"] != float64(730) {
		t.Fatalf("site = %v", site)
	}
	if want := `<script async src="` + c.base + `/count.js" data-site-code="` + code + `"></script>`; site["install_snippet"] != want {
		t.Fatalf("snippet = %v", site["install_snippet"])
	}
	if info := c.want(200, "GET", "/v1/sites/"+id, ""); info["has_data"] != false {
		t.Fatalf("info = %v", info)
	}

	// 같은 방문자가 /a 를 두 번, /b 를 한 번 연다.
	for _, p := range []string{"/a", "/a/", "/b?x=1"} {
		c.want(204, "POST", "/count", `{"site_code":"`+code+`","path":"`+p+`","referrer":"https://search.example/q?s=1"}`)
	}
	read := func() string {
		t.Helper()
		out := []any{
			c.want(200, "GET", "/v1/sites/"+id, ""),
			c.want(200, "GET", "/v1/sites/"+id+"/summary", ""),
			c.want(200, "GET", "/v1/sites/"+id+"/summary?path=/a/", ""),
			c.want(200, "GET", "/v1/sites/"+id+"/paths", ""),
			c.want(200, "GET", "/v1/sites/"+id+"/dimensions/referrer", ""),
			c.want(200, "GET", "/v1/admin/sites", ""),
		}
		return jsonString(t, out)
	}
	pending := read()
	if r.hits.Status().Buffered != 3 {
		t.Fatalf("버퍼 = %d, 플러시 전이어야 한다", r.hits.Status().Buffered)
	}
	if err := r.hits.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	flushed := read()
	if pending != flushed {
		t.Fatalf("플러시 전후가 다르다\n전: %s\n후: %s", pending, flushed)
	}

	sum := c.want(200, "GET", "/v1/sites/"+id+"/summary", "")
	if got := jsonString(t, sum["total"]); got != `{"views":3,"visits":1}` || sum["unit"] != "day" || len(sum["series"].([]any)) != 7 {
		t.Fatalf("summary = %v", sum)
	}
	paths := c.want(200, "GET", "/v1/sites/"+id+"/paths?limit=1", "")
	if got := jsonString(t, paths); got != `{"has_more":true,"items":[{"path":"/a","views":2,"visits":1}]}` {
		t.Fatalf("paths = %s", got)
	}
	ref := c.want(200, "GET", "/v1/sites/"+id+"/dimensions/referrer", "")
	if !strings.Contains(jsonString(t, ref), `"value":"https://search.example/q"`) {
		t.Fatalf("referrer = %v", ref)
	}
	today := c.want(200, "GET", "/v1/sites/"+id+"/summary?from="+sum["to"].(string), "")
	if today["unit"] != "hour" || len(today["series"].([]any)) != 24 {
		t.Fatalf("today = %v %d", today["unit"], len(today["series"].([]any)))
	}
	c.want(400, "GET", "/v1/sites/"+id+"/summary?from=2026-13-01", "")
	c.want(400, "GET", "/v1/sites/"+id+"/paths?limit=101", "")
	c.want(400, "GET", "/v1/sites/"+id+"/dimensions/nope", "")
	c.want(404, "GET", "/v1/sites/nope/summary", "")

	// 카운터 : 공개하기 전에는 없는 것으로 응답한다.
	c.want(404, "GET", "/counter?site_code="+code, "")
	c.want(200, "PATCH", "/v1/admin/sites/"+id, `{"counter_enabled":true}`)
	status, hd, body := c.do("GET", "/counter?site_code="+code, "", "Origin", "https://blog.example.com")
	want := `{"today":{"views":3,"visits":1},"total":{"views":3,"visits":1}}`
	if status != 200 || jsonString(t, body) != want {
		t.Fatalf("counter = %d %v", status, body)
	}
	if hd.Get("Access-Control-Allow-Origin") != "https://blog.example.com" || hd.Get("Cache-Control") != "public, max-age=60" || hd.Get("Vary") != "Origin" {
		t.Fatalf("counter headers = %v", hd)
	}
	if _, hd, _ := c.do("GET", "/counter?site_code="+code, "", "Origin", "https://other.example"); hd.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("다른 출처를 허용했다: %v", hd)
	}
	if got := jsonString(t, c.want(200, "GET", "/counter?site_code="+code+"&path=/a", "")); got != `{"today":{"views":2,"visits":1},"total":{"views":2,"visits":1}}` {
		t.Fatalf("path counter = %s", got)
	}
	if r.hits.Status().Buffered != 0 || read() == "" || jsonString(t, c.want(200, "GET", "/counter?site_code="+code, "")) != want {
		t.Fatal("카운터 조회가 집계를 바꿨다")
	}

	// 삭제하면 통계도 사라지고, 캐시에 남지 않아 수집도 거부한다.
	c.want(403, "DELETE", "/v1/admin/sites/"+id, "", "Origin", "https://evil.example")
	c.want(204, "DELETE", "/v1/admin/sites/"+id, "", "Origin", c.base)
	c.want(404, "DELETE", "/v1/admin/sites/"+id, "")
	c.want(404, "GET", "/v1/sites/"+id+"/summary", "")
	if status, _, _ := c.do("POST", "/count", `{"site_code":"`+code+`","path":"/a"}`); status != 404 {
		t.Fatalf("삭제한 사이트의 수집 = %d", status)
	}

	c.want(204, "POST", "/v1/auth/logout", "")
	c.want(401, "GET", "/v1/admin/sites", "")
}

func TestLoginRateLimit(t *testing.T) {
	_, c := apiServer(t)
	for range 5 {
		c.want(401, "POST", "/v1/auth/login", `{"password":"wrong password"}`)
	}
	if out := c.want(429, "POST", "/v1/auth/login", `{"password":"`+password+`"}`); out["code"] != "RATE_LIMITED" {
		t.Fatalf("out = %v", out)
	}
}

// 비밀번호를 설정하지 않으면 로그인할 수 없다.
func TestLoginDisabledWithoutPassword(t *testing.T) {
	_, url := startData(t, dataConf(t, t.TempDir()))
	c := &apiClient{t: t, base: url, http: http.DefaultClient}
	c.want(401, "POST", "/v1/auth/login", `{"password":""}`)
	c.want(401, "GET", "/v1/admin/sites", "", "Cookie", "licnt_session=9999999999.x")
}

// 월별 보관 파일처럼 누적 카운터 없이 시간 집계만 있는 사이트도 기록이 있는 것으로 본다.
func TestInfoHasDataWithoutTotals(t *testing.T) {
	r, c := apiServer(t)
	c.want(204, "POST", "/v1/auth/login", `{"password":"`+password+`"}`, "Origin", c.base)
	site := c.want(201, "POST", "/v1/admin/sites", `{"name":"Blog","domain":"blog.example.com","timezone":"Asia/Seoul"}`)
	id := site["site_id"].(string)
	if info := c.want(200, "GET", "/v1/sites/"+id, ""); info["has_data"] != false {
		t.Fatalf("빈 사이트 info = %v", info)
	}
	err := r.repo.Write(context.Background(), func(ctx context.Context, tx store.Tx) error {
		return tx.ApplyDelta(ctx, model.Delta{Pages: map[model.PageKey]model.Count{
			{SiteID: id, Hour: time.Date(2026, 10, 5, 3, 0, 0, 0, time.UTC).Unix()}: {Views: 3, Visits: 2},
		}})
	})
	if err != nil {
		t.Fatal(err)
	}
	if info := c.want(200, "GET", "/v1/sites/"+id, ""); info["has_data"] != true {
		t.Fatalf("시간 집계만 있는 사이트 info = %v", info)
	}
}
