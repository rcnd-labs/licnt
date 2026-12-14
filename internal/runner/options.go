package runner

import (
	"github.com/rcnd-labs/rcnd-common/apps"

	"github.com/gtcheols/rcnd-licnt/internal/base/config"
)

// Options 는 licnt 서버의 실행 옵션(실행 방식, 설정 로딩, 로거)이다.
//
// apps 의 공통 flag 에 대응하는 설정 키는 flag 의 값이 설정 파일보다 우선하므로,
// licnt 의 기본값은 설정 파일이 아니라 같은 이름의 flag 를 다시 등록해 정한다. (환경변수는 flag 보다 우선한다)
func Options() []apps.AppOption {
	return []apps.AppOption{
		apps.WithRunAs(apps.RunAsServer),
		apps.WithConfigRequired(false),
		apps.WithCustFlag(apps.FlagTypeString, "shutdownTimeout", config.DefaultShutdownTimeout,
			"finalizers shutdown timeout (duration)", "shutdown_timeout"),
		// 파일시스템이 메모리인 환경을 기본으로 하므로 파일 로그를 쓰지 않는다.
		apps.WithCustFlag(apps.FlagTypeString, "logBasePath", "", "log base path (empty: no log file)", "log_base_path"),
		apps.WithCustEnv(config.KeyServerPort, "PORT", "HTTP listen port"),
		// 점이 있는 설정 키는 환경변수 이름으로 바로 읽히지 않으므로 하나씩 연결한다.
		apps.WithCustEnv(config.KeyStorePath, "STORE_PATH", "local db file path"),
		apps.WithCustEnv(config.KeyStoreMaxSizeMB, "STORE_MAX_SIZE_MB", "db size warning threshold (MB)"),
		apps.WithCustEnv(config.KeyReplicaURL, "REPLICA_URL", "replica location (gs://bucket/path or file path)"),
		apps.WithCustEnv(config.KeyArchiveURL, "ARCHIVE_URL", "monthly archive location (empty: replica url + -archive, off: no archive)"),
		apps.WithCustEnv(config.KeyReplicaShutdownSync, "REPLICA_SHUTDOWN_SYNC_TIMEOUT", "final replica sync time at shutdown (duration)"),
		apps.WithCustEnv(config.KeyReplicaRetention, "REPLICA_RETENTION", "how long past snapshots are kept (duration, 0 = default)"),
		apps.WithCustEnv(config.KeyReplicaCompact, "REPLICA_COMPACT_INTERVAL", "replica compaction interval (duration, 0 = default)"),
		apps.WithCustEnv(config.KeyReplicaSnapshot, "REPLICA_SNAPSHOT_INTERVAL", "new snapshot interval (duration, 0 = default)"),
		apps.WithCustEnv(config.KeyLeaseTTL, "LEASE_TTL", "writer lease ttl (duration)"),
		apps.WithCustEnv(config.KeyHitFlushInterval, "HIT_FLUSH_INTERVAL", "hit flush interval (duration)"),
		apps.WithCustEnv(config.KeyHitFlushMaxHits, "HIT_FLUSH_MAX_HITS", "hits buffered before an early flush"),
		apps.WithCustEnv(config.KeyHitBufferMaxHits, "HIT_BUFFER_MAX_HITS", "max buffered hits while flush keeps failing"),
		apps.WithCustEnv(config.KeyHitFlushTimeout, "HIT_FLUSH_TIMEOUT", "one flush deadline (duration)"),
		apps.WithCustEnv(config.KeyCollectMaxBodyBytes, "COLLECT_MAX_BODY_BYTES", "max request body of the collect api"),
		apps.WithCustEnv(config.KeyCollectSessionTTL, "COLLECT_SESSION_TTL", "how long a visit lasts from its first hit (duration)"),
		apps.WithCustEnv(config.KeyCollectSaltRotation, "COLLECT_SALT_ROTATION", "visitor hash salt rotation (duration, >= session ttl)"),
		apps.WithCustEnv(config.KeyCollectRateLimit, "COLLECT_RATE_LIMIT_PER_MINUTE", "collect requests per minute per ip (0 = unlimited, not in prod)"),
		apps.WithCustEnv(config.KeyCollectMaxPaths, "COLLECT_MAX_PATHS_PER_SITE", "max distinct paths per site"),
		apps.WithCustEnv(config.KeyServerScriptMaxAge, "SERVER_SCRIPT_MAX_AGE", "count.js cache max age (duration)"),
		apps.WithCustEnv(config.KeyServerBaseURL, "SERVER_BASE_URL", "public url of this service (https://host)"),
		apps.WithCustEnv(config.KeyAdminPasswordHash, "ADMIN_PASSWORD_HASH", "admin password hash (secret, licnt-tool hash-password)"),
		apps.WithCustEnv(config.KeyAdminSessionKey, "ADMIN_SESSION_KEY", "session signing key (secret, 32+ bytes)"),
		apps.WithCustEnv(config.KeyAdminSessionTTL, "ADMIN_SESSION_TTL", "admin session lifetime (duration)"),
		apps.WithCustEnv(config.KeyCounterCacheMaxAge, "COUNTER_CACHE_MAX_AGE", "counter api cache max age (duration)"),
		apps.WithCustEnv(config.KeyStatsRetentionDays, "STATS_DEFAULT_RETENTION_DAYS", "default retention days of a new site"),
		apps.WithCustEnv(config.KeyCollectMaxValues, "COLLECT_MAX_VALUES_PER_DAY", "max distinct values per site, day and dimension kind"),
		apps.WithCustEnv(config.KeyStatsDetailDays, "STATS_DETAIL_RETENTION_DAYS", "days to keep hourly and per-page dimension stats"),
		apps.WithLoggerInitializer(loggerInitializer()),
	}
}
