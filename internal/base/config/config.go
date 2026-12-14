// Package config 는 licnt 의 설정을 읽고 검증한다.
package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/rcnd-labs/rcnd-common/apps"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

// 설정 키.
const (
	KeyServerPort          = "server.port"
	KeyStorePath           = "store.path"
	KeyStoreMaxSizeMB      = "store.max_size_mb"
	KeyReplicaURL          = "replica.url"
	KeyArchiveURL          = "archive.url"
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
	KeyCollectSessionTTL   = "collect.session_ttl"
	KeyCollectSaltRotation = "collect.salt_rotation"
	KeyCollectRateLimit    = "collect.rate_limit_per_minute"
	KeyCollectMaxPaths     = "collect.max_paths_per_site"
	KeyCollectMaxValues    = "collect.max_values_per_day"
	KeyServerScriptMaxAge  = "server.script_max_age"
	KeyServerBaseURL       = "server.base_url"
	KeyAdminPasswordHash   = "admin.password_hash"
	KeyAdminSessionKey     = "admin.session_key"
	KeyAdminSessionTTL     = "admin.session_ttl"
	KeyCounterCacheMaxAge  = "counter.cache_max_age"
	KeyStatsRetentionDays  = "stats.default_retention_days"
	KeyStatsDetailDays     = "stats.detail_retention_days"
)

// 기본값.
const (
	DefaultPort = 8080
	// DefaultShutdownTimeout 은 Cloud Run 의 종료 유예 10초에 여유를 둔 값이다.
	DefaultShutdownTimeout = "8s"

	DefaultReplicaShutdownSync = 3 * time.Second
	// DefaultLeaseTTL 은 작성 권한의 유효 시간이다. 권한은 쓰는 동안만 가지므로 비정상 종료했거나
	// 복제에 실패한 인스턴스의 권한이 풀리기까지의 시간이며, 복제 한 번의 마감이기도 하다.
	DefaultLeaseTTL        = 30 * time.Second
	DefaultFlushInterval   = 60 * time.Second
	DefaultFlushMaxHits    = 1000
	DefaultBufferMaxHits   = 10000
	DefaultFlushTimeout    = 10 * time.Second
	DefaultMaxBodyBytes    = 4096
	DefaultSessionTTL      = 8 * time.Hour
	DefaultSaltRotation    = 8 * time.Hour
	DefaultRateLimit       = 120
	DefaultMaxPaths        = 10000
	DefaultMaxValues       = 500
	DefaultScriptMaxAge    = time.Hour
	DefaultAdminSessionTTL = 720 * time.Hour
	DefaultCounterMaxAge   = time.Minute
	DefaultRetentionDays   = 730
	DefaultDetailDays      = 90
	DefaultStoreMaxSizeMB  = 150
)

// ConfigVo 는 licnt 의 설정이다.
type ConfigVo struct {
	apps.BaseAppConf

	Port int

	// StorePath 는 로컬 DB 파일 경로이다. 복제본이 원본이고 이 파일은 복원한 사본이다.
	// Cloud Run 에서는 파일시스템이 메모리이므로 DB 크기가 메모리 한도를 쓴다.
	StorePath string
	// StoreMaxSizeMB 를 넘으면 시스템 상태 화면에서 경고한다. (복원 시간을 지키기 위한 값)
	StoreMaxSizeMB int
	// ReplicaURL 은 복제본 위치(gs://bucket/path 또는 파일 경로)이다. 비우면 복제하지 않는다. (로컬 개발)
	ReplicaURL string
	// ArchiveURL 은 월별 보관 파일의 위치이다. 비우면 ReplicaURL 뒤에 "-archive" 를 붙인 위치이고, "off" 이면 보관하지 않는다.
	ArchiveURL          string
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

	SessionTTL         time.Duration // 방문 유지 시간
	SaltRotation       time.Duration // 솔트 교체 주기. SessionTTL 보다 짧을 수 없다
	RateLimitPerMinute int           // IP 별 수집 요청 상한. 0 은 제한 없음 (prod 는 불가)
	MaxPathsPerSite    int
	MaxValuesPerDay    int // 사이트의 한 날짜·종류별 서로 다른 항목 값의 상한
	ScriptMaxAge       time.Duration

	// BaseURL 은 서비스 주소(https://host)이다. 설치 코드와 출처 확인에 쓴다. 비우면 요청의 주소를 쓴다.
	BaseURL string
	// AdminPasswordHash 와 AdminSessionKey 는 비밀값이다. prod 에서는 필수이고, 그 밖에서 비우면 로그인할 수 없다.
	AdminPasswordHash    model.Private
	AdminSessionKey      model.Private
	AdminSessionTTL      time.Duration
	CounterCacheMaxAge   time.Duration
	DefaultRetentionDays int // 사이트를 만들 때의 집계 보관 일수
	DetailRetentionDays  int // 시간 단위 집계와 페이지별 항목 집계를 남기는 일수
}

// Load 는 로딩된 설정에서 ConfigVo 를 만들고 검증한다.
func Load(base *apps.BaseAppConf) (*ConfigVo, error) {
	conf := &ConfigVo{
		BaseAppConf: *base,
		Port:        apps.GetConfInt(KeyServerPort, DefaultPort),
		StorePath:   apps.GetConfStr(KeyStorePath, filepath.Join(os.TempDir(), "licnt", "licnt.db")),
		ReplicaURL:  apps.GetConfStr(KeyReplicaURL, ""),
		ArchiveURL:  apps.GetConfStr(KeyArchiveURL, ""),

		StoreMaxSizeMB: apps.GetConfInt(KeyStoreMaxSizeMB, DefaultStoreMaxSizeMB),

		HitFlushMaxHits:     apps.GetConfInt(KeyHitFlushMaxHits, DefaultFlushMaxHits),
		HitBufferMaxHits:    apps.GetConfInt(KeyHitBufferMaxHits, DefaultBufferMaxHits),
		CollectMaxBodyBytes: apps.GetConfInt64(KeyCollectMaxBodyBytes, DefaultMaxBodyBytes),

		RateLimitPerMinute: apps.GetConfInt(KeyCollectRateLimit, DefaultRateLimit),
		MaxPathsPerSite:    apps.GetConfInt(KeyCollectMaxPaths, DefaultMaxPaths),
		MaxValuesPerDay:    apps.GetConfInt(KeyCollectMaxValues, DefaultMaxValues),

		BaseURL:              apps.GetConfStr(KeyServerBaseURL, ""),
		AdminPasswordHash:    model.Private(apps.GetConfStr(KeyAdminPasswordHash, "")),
		AdminSessionKey:      model.Private(apps.GetConfStr(KeyAdminSessionKey, "")),
		DefaultRetentionDays: apps.GetConfInt(KeyStatsRetentionDays, DefaultRetentionDays),
		DetailRetentionDays:  apps.GetConfInt(KeyStatsDetailDays, DefaultDetailDays),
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
		{&conf.SessionTTL, KeyCollectSessionTTL, DefaultSessionTTL},
		{&conf.SaltRotation, KeyCollectSaltRotation, DefaultSaltRotation},
		{&conf.ScriptMaxAge, KeyServerScriptMaxAge, DefaultScriptMaxAge},
		{&conf.AdminSessionTTL, KeyAdminSessionTTL, DefaultAdminSessionTTL},
		{&conf.CounterCacheMaxAge, KeyCounterCacheMaxAge, DefaultCounterMaxAge},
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
	if c.StoreMaxSizeMB < 1 {
		return fmt.Errorf("config: %s must be positive, got %d", KeyStoreMaxSizeMB, c.StoreMaxSizeMB)
	}
	for _, p := range []struct {
		key string
		d   time.Duration
	}{
		{KeyReplicaShutdownSync, c.ReplicaShutdownSync},
		{KeyLeaseTTL, c.LeaseTTL},
		{KeyHitFlushInterval, c.HitFlushInterval},
		{KeyHitFlushTimeout, c.HitFlushTimeout},
		{KeyCollectSessionTTL, c.SessionTTL},
		{KeyCollectSaltRotation, c.SaltRotation},
		{KeyServerScriptMaxAge, c.ScriptMaxAge},
		{KeyAdminSessionTTL, c.AdminSessionTTL},
		{KeyCounterCacheMaxAge, c.CounterCacheMaxAge},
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
		{KeyCollectMaxPaths, int64(c.MaxPathsPerSite)},
		{KeyCollectMaxValues, int64(c.MaxValuesPerDay)},
		{KeyStatsRetentionDays, int64(c.DefaultRetentionDays)},
		{KeyStatsDetailDays, int64(c.DetailRetentionDays)},
	} {
		if p.n < 1 {
			return fmt.Errorf("config: %s must be at least 1, got %d", p.key, p.n)
		}
	}
	if c.HitBufferMaxHits < c.HitFlushMaxHits {
		return fmt.Errorf("config: %s (%d) must not be less than %s (%d)",
			KeyHitBufferMaxHits, c.HitBufferMaxHits, KeyHitFlushMaxHits, c.HitFlushMaxHits)
	}
	if c.SaltRotation < c.SessionTTL {
		return fmt.Errorf("config: %s (%s) must not be shorter than %s (%s)",
			KeyCollectSaltRotation, c.SaltRotation, KeyCollectSessionTTL, c.SessionTTL)
	}
	if c.RateLimitPerMinute < 0 || (c.IsProd() && c.RateLimitPerMinute == 0) {
		return fmt.Errorf("config: %s must be positive when stage is prod and never negative, got %d", KeyCollectRateLimit, c.RateLimitPerMinute)
	}
	if c.BaseURL != "" {
		u, err := url.Parse(c.BaseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || (u.Path != "" && u.Path != "/") {
			return fmt.Errorf("config: %s must look like https://host", KeyServerBaseURL)
		}
	}
	if c.IsProd() && (c.AdminPasswordHash == "" || c.AdminSessionKey == "") {
		return fmt.Errorf("config: %s and %s are required when stage is prod", KeyAdminPasswordHash, KeyAdminSessionKey)
	}
	if c.IsProd() && c.ReplicaURL == "" {
		return fmt.Errorf("config: %s is required when stage is prod (데이터가 유실됨)", KeyReplicaURL)
	}
	return nil
}
