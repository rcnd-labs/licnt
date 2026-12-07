// Package config 는 licnt 의 설정을 읽고 검증한다.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/gtcheols/rcnd-common/apps"
)

// 설정 키.
const (
	KeyServerPort          = "server.port"
	KeyStorePath           = "store.path"
	KeyReplicaURL          = "replica.url"
	KeyReplicaShutdownSync = "replica.shutdown_sync_timeout"
	KeyReplicaRetention    = "replica.retention"
	KeyReplicaCompact      = "replica.compact_interval"
	KeyReplicaSnapshot     = "replica.snapshot_interval"
	KeyLeaseTTL            = "lease.ttl"
	KeyHitFlushInterval    = "hit.flush_interval"
	KeyHitFlushMaxHits     = "hit.flush_max_hits"
	KeyHitBufferMaxHits    = "hit.buffer_max_hits"
	KeyHitFlushTimeout     = "hit.flush_timeout"
	KeyCollectMaxBodyBytes = "collect.max_body_bytes"
	KeyTestSiteCode        = "test_site.code"
	KeyTestSiteName        = "test_site.name"
	KeyTestSiteDomain      = "test_site.domain"
)

// 기본값.
const (
	DefaultPort = 8080
	// DefaultShutdownTimeout 은 Cloud Run 의 종료 유예 10초에 여유를 둔 값이다.
	DefaultShutdownTimeout = "8s"

	DefaultReplicaShutdownSync = 3 * time.Second
	// DefaultLeaseTTL 은 작성 권한의 유효 시간이다. 플러시 간격보다 길어야 플러시마다 다시 얻지 않는다.
	// 남은 시간이 절반 이하일 때만 갱신하므로 이 값이 길수록 갱신(GCS 쓰기)이 줄지만, 비정상 종료한
	// 인스턴스의 권한이 풀릴 때까지 다른 인스턴스가 기다리는 시간이 길어진다. 실환경 측정 뒤 확정한다.
	DefaultLeaseTTL         = 3 * time.Minute
	DefaultFlushInterval    = 60 * time.Second
	DefaultFlushMaxHits     = 1000
	DefaultBufferMaxHits    = 10000
	DefaultFlushTimeout     = 10 * time.Second
	DefaultMaxBodyBytes     = 4096
	DefaultTestSiteCode     = "test"
	DefaultTestSiteName     = "test site"
	DefaultTestSiteTimeZone = "UTC"
)

// ConfigVo 는 licnt 의 설정이다.
type ConfigVo struct {
	apps.BaseAppConf

	Port int

	// StorePath 는 로컬 DB 파일 경로이다. 복제본이 원본이고 이 파일은 복원한 사본이다.
	// Cloud Run 에서는 파일시스템이 메모리이므로 DB 크기가 메모리 한도를 쓴다.
	StorePath string
	// ReplicaURL 은 복제본 위치(gs://bucket/path 또는 파일 경로)이다. 비우면 복제하지 않는다. (로컬 개발)
	ReplicaURL          string
	ReplicaShutdownSync time.Duration
	// ReplicaRetention, ReplicaCompactInterval, ReplicaSnapshotInterval 은 복제본의 보관 기간과 압축·스냅샷 주기이다.
	// 0 이면 복제 구현의 기본값을 쓴다. 큰 DB 의 복원 시간과 메모리를 보고 M3 에서 확정한다.
	ReplicaRetention        time.Duration
	ReplicaCompactInterval  time.Duration
	ReplicaSnapshotInterval time.Duration
	LeaseTTL                time.Duration

	HitFlushInterval    time.Duration
	HitFlushMaxHits     int
	HitBufferMaxHits    int
	HitFlushTimeout     time.Duration
	CollectMaxBodyBytes int64

	// TestSiteCode 가 있고 stage 가 prod 가 아니면 시작할 때 그 코드의 시험 사이트를 만든다.
	TestSiteCode   string
	TestSiteName   string
	TestSiteDomain string
}

// Load 는 로딩된 설정에서 ConfigVo 를 만들고 검증한다.
func Load(base *apps.BaseAppConf) (*ConfigVo, error) {
	conf := &ConfigVo{
		BaseAppConf: *base,
		Port:        apps.GetConfInt(KeyServerPort, DefaultPort),
		StorePath:   apps.GetConfStr(KeyStorePath, filepath.Join(os.TempDir(), "licnt", "licnt.db")),
		ReplicaURL:  apps.GetConfStr(KeyReplicaURL, ""),

		HitFlushMaxHits:     apps.GetConfInt(KeyHitFlushMaxHits, DefaultFlushMaxHits),
		HitBufferMaxHits:    apps.GetConfInt(KeyHitBufferMaxHits, DefaultBufferMaxHits),
		CollectMaxBodyBytes: apps.GetConfInt64(KeyCollectMaxBodyBytes, DefaultMaxBodyBytes),

		TestSiteCode:   apps.GetConfStr(KeyTestSiteCode, ""),
		TestSiteName:   apps.GetConfStr(KeyTestSiteName, DefaultTestSiteName),
		TestSiteDomain: apps.GetConfStr(KeyTestSiteDomain, ""),
	}
	for _, d := range []struct {
		dst      *time.Duration
		key      string
		fallback time.Duration
	}{
		{&conf.ReplicaShutdownSync, KeyReplicaShutdownSync, DefaultReplicaShutdownSync},
		{&conf.ReplicaRetention, KeyReplicaRetention, 0},
		{&conf.ReplicaCompactInterval, KeyReplicaCompact, 0},
		{&conf.ReplicaSnapshotInterval, KeyReplicaSnapshot, 0},
		{&conf.LeaseTTL, KeyLeaseTTL, DefaultLeaseTTL},
		{&conf.HitFlushInterval, KeyHitFlushInterval, DefaultFlushInterval},
		{&conf.HitFlushTimeout, KeyHitFlushTimeout, DefaultFlushTimeout},
	} {
		v, err := duration(d.key, d.fallback)
		if err != nil {
			return nil, err
		}
		*d.dst = v
	}
	if err := conf.validate(); err != nil {
		return nil, err
	}
	return conf, nil
}

func duration(key string, fallback time.Duration) (time.Duration, error) {
	s := apps.GetConfStr(key, "")
	if s == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("config: %s: %w", key, err)
	}
	return d, nil
}

// IsProd 는 운영 stage 인지 알려 준다.
func (c *ConfigVo) IsProd() bool { return c.Stage == apps.StageTypeProd }

func (c *ConfigVo) validate() error {
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("config: %s must be between 1 and 65535, got %d", KeyServerPort, c.Port)
	}
	if c.StorePath == "" {
		return fmt.Errorf("config: %s is required", KeyStorePath)
	}
	for _, p := range []struct {
		key string
		d   time.Duration
	}{
		{KeyReplicaShutdownSync, c.ReplicaShutdownSync},
		{KeyLeaseTTL, c.LeaseTTL},
		{KeyHitFlushInterval, c.HitFlushInterval},
		{KeyHitFlushTimeout, c.HitFlushTimeout},
	} {
		if p.d <= 0 {
			return fmt.Errorf("config: %s must be positive, got %s", p.key, p.d)
		}
	}
	for _, p := range []struct {
		key string
		d   time.Duration
	}{
		{KeyReplicaRetention, c.ReplicaRetention},
		{KeyReplicaCompact, c.ReplicaCompactInterval},
		{KeyReplicaSnapshot, c.ReplicaSnapshotInterval},
	} {
		if p.d < 0 {
			return fmt.Errorf("config: %s must not be negative, got %s", p.key, p.d)
		}
	}
	for _, p := range []struct {
		key string
		n   int64
	}{
		{KeyHitFlushMaxHits, int64(c.HitFlushMaxHits)},
		{KeyHitBufferMaxHits, int64(c.HitBufferMaxHits)},
		{KeyCollectMaxBodyBytes, c.CollectMaxBodyBytes},
	} {
		if p.n < 1 {
			return fmt.Errorf("config: %s must be at least 1, got %d", p.key, p.n)
		}
	}
	if c.HitBufferMaxHits < c.HitFlushMaxHits {
		return fmt.Errorf("config: %s (%d) must not be less than %s (%d)",
			KeyHitBufferMaxHits, c.HitBufferMaxHits, KeyHitFlushMaxHits, c.HitFlushMaxHits)
	}
	if c.IsProd() && c.ReplicaURL == "" {
		return fmt.Errorf("config: %s is required when stage is prod (데이터가 유실됨)", KeyReplicaURL)
	}
	return nil
}
