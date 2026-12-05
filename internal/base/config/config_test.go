package config

import (
	"testing"

	"github.com/gtcheols/rcnd-common/apps"
)

func TestLoadDefaults(t *testing.T) {
	conf, err := Load(&apps.BaseAppConf{AppID: "licnt-test"})
	if err != nil {
		t.Fatal(err)
	}
	if conf.Port != DefaultPort || conf.AppID != "licnt-test" {
		t.Fatalf("unexpected config: %+v", conf)
	}
}

func TestValidatePort(t *testing.T) {
	for _, port := range []int{-1, 0, 65536} {
		if err := (&ConfigVo{Port: port}).validate(); err == nil {
			t.Errorf("port %d: want error", port)
		}
	}
	for _, port := range []int{1, 8080, 65535} {
		if err := (&ConfigVo{Port: port}).validate(); err != nil {
			t.Errorf("port %d: %v", port, err)
		}
	}
}
