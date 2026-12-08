package runner

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gtcheols/rcnd-licnt/internal/base/config"
	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

// dataConf 는 임시 디렉터리의 파일 복제본을 쓰는 설정이다. 같은 replicaDir 를 가리키면 같은 복제본이다.
func dataConf(t *testing.T, replicaDir string) *config.ConfigVo {
	t.Helper()
	conf := &config.ConfigVo{
		StorePath:           filepath.Join(t.TempDir(), "db", "licnt.db"),
		ReplicaURL:          "file://" + replicaDir,
		ReplicaShutdownSync: 2 * time.Second,
		LeaseTTL:            time.Minute,
		HitFlushInterval:    time.Hour, // 종료 때와 직접 호출할 때만 플러시한다
		HitFlushMaxHits:     1000,
		HitBufferMaxHits:    10000,
		HitFlushTimeout:     10 * time.Second,
		CollectMaxBodyBytes: 4096,
	}
	// 인스턴스마다 달라야 한다. 실제 실행에서는 apps 가 만들어 준 값이 들어온다.
	conf.InstanceID = fmt.Sprintf("test-%d", testInstanceSeq.Add(1))
	return conf
}

var testInstanceSeq atomic.Int64

// addSite 는 그 코드의 사이트가 없으면 만든다.
func addSite(t *testing.T, r *Runner, code string) {
	t.Helper()
	err := r.repo.Read(context.Background(), func(ctx context.Context, rd store.Reader) error {
		_, err := rd.GetSiteByCode(ctx, code)
		return err
	})
	if err == nil {
		return
	}
	if err := r.repo.Write(context.Background(), func(ctx context.Context, tx store.Tx) error {
		return tx.UpsertSite(ctx, model.Site{SiteID: "site-" + code, SiteCode: code, Name: code, Timezone: "UTC", CreatedAt: time.Now()})
	}); err != nil {
		t.Fatal(err)
	}
}

func startData(t *testing.T, conf *config.ConfigVo) (*Runner, string) {
	t.Helper()
	r := New()
	r.conf = conf
	if err := r.assembleData(context.Background()); err != nil {
		t.Fatal(err)
	}
	addSite(t, r, "t")
	if err := r.assemble(conf); err != nil {
		t.Fatal(err)
	}
	if err := r.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Finalize(context.Background()) })
	return r, fmt.Sprintf("http://127.0.0.1:%d", r.addr.(*net.TCPAddr).Port)
}

func count(t *testing.T, url, path string) int {
	t.Helper()
	status, _, err := get(url + "/count?site_code=t&path=" + path)
	if err != nil || status != http.StatusOK {
		t.Fatalf("count status = %d, err = %v", status, err)
	}
	return status
}

func total(t *testing.T, r *Runner, path string) int64 {
	t.Helper()
	var c model.Count
	err := r.repo.Read(context.Background(), func(ctx context.Context, rd store.Reader) error {
		site, err := rd.GetSiteByCode(ctx, "t")
		if err != nil {
			return err
		}
		c, err = rd.GetTotal(ctx, site.SiteID, path)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return c.Views
}

// 정상 종료하면 마지막 플러시와 복제까지 끝나고, 로컬 DB 를 잃어도 복제본에서 이어진다.
func TestPersistAcrossRestart(t *testing.T) {
	replicaDir := t.TempDir()

	a, urlA := startData(t, dataConf(t, replicaDir))
	for range 3 {
		count(t, urlA, "/a")
	}
	count(t, urlA, "/b")
	a.Finalize(context.Background())

	// 로컬 DB 는 새 경로이므로 복제본에서만 복원할 수 있다.
	b, _ := startData(t, dataConf(t, replicaDir))
	if got := total(t, b, "/a"); got != 3 {
		t.Fatalf("/a = %d, want 3", got)
	}
	if got := total(t, b, ""); got != 4 {
		t.Fatalf("사이트 전체 = %d, want 4", got)
	}
}

// 두 인스턴스가 함께 떠 있어도 쓰기는 번갈아 직렬화되고, 서로의 변경을 덮지 않는다.
// 쉬는 인스턴스는 권한을 쥐지 않으므로 다른 인스턴스가 바로 쓸 수 있다.
func TestTwoInstancesTakeTurns(t *testing.T) {
	replicaDir := t.TempDir()

	a, urlA := startData(t, dataConf(t, replicaDir))
	b, urlB := startData(t, dataConf(t, replicaDir))
	for _, step := range []struct {
		r   *Runner
		url string
	}{{a, urlA}, {b, urlB}, {a, urlA}, {b, urlB}} {
		count(t, step.url, "/a")
		if err := step.r.hits.Flush(context.Background()); err != nil {
			t.Fatal(err)
		}
		if step.r.repo.Status().Writer {
			t.Fatal("플러시 뒤에 작성 권한을 쥐고 있다")
		}
	}
	b.Finalize(context.Background())
	a.Finalize(context.Background())

	c, _ := startData(t, dataConf(t, replicaDir))
	if got := total(t, c, "/a"); got != 4 {
		t.Fatalf("/a = %d, want 4", got)
	}
}

// 복제본이 손상됐으면 빈 DB 로 시작하지 않고 시작 자체를 실패한다.
func TestStartupFailsWhenReplicaIsDamaged(t *testing.T) {
	replicaDir := t.TempDir()
	a, urlA := startData(t, dataConf(t, replicaDir))
	count(t, urlA, "/a")
	a.Finalize(context.Background())

	// 복제본의 L0 파일을 모두 읽을 수 없는 내용으로 바꾼다.
	var damaged int
	_ = filepath.WalkDir(replicaDir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && filepath.Ext(p) == ".ltx" {
			damaged++
			return os.WriteFile(p, []byte("garbage"), 0o644)
		}
		return nil
	})
	if damaged == 0 {
		t.Fatal("손상시킬 복제본 파일이 없다")
	}

	r := New()
	r.conf = dataConf(t, replicaDir)
	if err := r.assembleData(context.Background()); err == nil {
		r.Finalize(context.Background())
		t.Fatal("손상된 복제본인데 시작했다")
	}
}

func TestHealthReflectsRepository(t *testing.T) {
	_, url := startData(t, dataConf(t, t.TempDir()))
	if status, body, err := get(url + "/health/check"); err != nil || status != http.StatusOK {
		t.Fatalf("status=%d body=%s err=%v", status, body, err)
	}
}

func TestReplicaRequiresInstanceID(t *testing.T) {
	conf := dataConf(t, t.TempDir())
	conf.InstanceID = ""
	if _, _, err := newReplica(conf); err == nil {
		t.Fatal("인스턴스 ID 가 비어 있는데 오류가 나지 않았다")
	}
}
