package config

import (
	"strings"
	"testing"
	"time"

	"github.com/rcnd-labs/rcnd-common/apps"
)

func TestLoadDefaults(t *testing.T) {
	conf, err := Load(&apps.BaseAppConf{AppID: "licnt-test"})
	if err != nil {
		t.Fatal(err)
	}
	if conf.Port != DefaultPort || conf.AppID != "licnt-test" {
		t.Fatalf("unexpected config: %+v", conf)
	}
	if conf.LeaseTTL != DefaultLeaseTTL || conf.HitFlushInterval != DefaultFlushInterval ||
		conf.HitFlushMaxHits != DefaultFlushMaxHits || conf.CollectMaxBodyBytes != DefaultMaxBodyBytes {
		t.Fatalf("기본값이 다르다: %+v", conf)
	}
	if conf.StorePath == "" || conf.ReplicaURL != "" || conf.AdminPasswordHash != "" {
		t.Fatalf("기본값이 다르다: %+v", conf)
	}
}

func valid() *ConfigVo {
	return &ConfigVo{
		Port: 8080, StorePath: "/tmp/x.db",
		ReplicaShutdownSync: time.Second, LeaseTTL: time.Second, HitFlushInterval: time.Second, HitFlushTimeout: time.Second,
		HitFlushMaxHits: 10, HitBufferMaxHits: 100, CollectMaxBodyBytes: 100,
		SessionTTL: time.Hour, SaltRotation: time.Hour, ScriptMaxAge: time.Hour, MaxPathsPerSite: 10,
		AdminSessionTTL: time.Hour, CounterCacheMaxAge: time.Minute, DefaultRetentionDays: 730, DetailRetentionDays: 90, MaxValuesPerDay: 500, StoreMaxSizeMB: 150,
	}
}

func TestValidate(t *testing.T) {
	if err := valid().validate(); err != nil {
		t.Fatal(err)
	}
	for name, mod := range map[string]func(*ConfigVo){
		"포트 0":      func(c *ConfigVo) { c.Port = 0 },
		"포트 65536":  func(c *ConfigVo) { c.Port = 65536 },
		"DB 경로 없음":  func(c *ConfigVo) { c.StorePath = "" },
		"임대 TTL 0":  func(c *ConfigVo) { c.LeaseTTL = 0 },
		"보관 기간 음수":  func(c *ConfigVo) { c.ReplicaRetention = -time.Second },
		"플러시 간격 음수": func(c *ConfigVo) { c.HitFlushInterval = -time.Second },
		"플러시 건수 0":  func(c *ConfigVo) { c.HitFlushMaxHits = 0 },
		"버퍼가 플러시 건수보다 작음":   func(c *ConfigVo) { c.HitBufferMaxHits = 5 },
		"솔트 교체가 방문 유지보다 짧음": func(c *ConfigVo) { c.SaltRotation = time.Minute },
		"요청 제한 음수":          func(c *ConfigVo) { c.RateLimitPerMinute = -1 },
		"운영인데 요청 제한 없음":     func(c *ConfigVo) { c.Stage, c.ReplicaURL = apps.StageTypeProd, "gs://b/p" },
		"본문 상한 0":           func(c *ConfigVo) { c.CollectMaxBodyBytes = 0 },
		"운영인데 복제본 없음":       func(c *ConfigVo) { c.Stage = apps.StageTypeProd },
		"운영인데 관리자 비밀값 없음": func(c *ConfigVo) {
			c.Stage, c.ReplicaURL, c.RateLimitPerMinute = apps.StageTypeProd, "gs://b/p", 120
		},
		"서비스 주소에 경로":    func(c *ConfigVo) { c.BaseURL = "https://a.example.com/x" },
		"서비스 주소에 스킴 없음": func(c *ConfigVo) { c.BaseURL = "a.example.com" },
		"기본 보관 일수 0":    func(c *ConfigVo) { c.DefaultRetentionDays = 0 },
	} {
		c := valid()
		mod(c)
		if err := c.validate(); err == nil {
			t.Errorf("%s: 오류가 나와야 한다", name)
		}
	}
	prod := valid()
	prod.Stage, prod.ReplicaURL, prod.RateLimitPerMinute = apps.StageTypeProd, "gs://b/p", 120
	prod.AdminPasswordHash, prod.AdminSessionKey = "h", "k"
	if err := prod.validate(); err != nil {
		t.Fatalf("운영 + 복제본: %v", err)
	}
}

func TestDurationParsing(t *testing.T) {
	if _, err := duration("no.such.key", time.Second); err != nil {
		t.Fatal(err)
	}
	if err := (&ConfigVo{}).validate(); err == nil || !strings.Contains(err.Error(), "config:") {
		t.Fatalf("err = %v", err)
	}
}
