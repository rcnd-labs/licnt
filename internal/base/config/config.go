// Package config 는 licnt 의 설정을 읽고 검증한다.
package config

import (
	"fmt"

	"github.com/gtcheols/rcnd-common/apps"
)

// 설정 키.
const (
	KeyServerPort = "server.port"
)

// 기본값.
const (
	DefaultPort = 8080
	// DefaultShutdownTimeout 은 Cloud Run 의 종료 유예 10초에 여유를 둔 값이다.
	DefaultShutdownTimeout = "8s"
)

// ConfigVo 는 licnt 의 설정이다.
type ConfigVo struct {
	apps.BaseAppConf

	Port int
}

// Load 는 로딩된 설정에서 ConfigVo 를 만들고 검증한다.
func Load(base *apps.BaseAppConf) (*ConfigVo, error) {
	conf := &ConfigVo{
		BaseAppConf: *base,
		Port:        apps.GetConfInt(KeyServerPort, DefaultPort),
	}
	if err := conf.validate(); err != nil {
		return nil, err
	}
	return conf, nil
}

func (c *ConfigVo) validate() error {
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("config: %s must be between 1 and 65535, got %d", KeyServerPort, c.Port)
	}
	return nil
}
