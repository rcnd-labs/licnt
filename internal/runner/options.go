package runner

import (
	"github.com/gtcheols/rcnd-common/apps"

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
		apps.WithLoggerInitializer(apps.DefaultLoggerInitializer()),
	}
}
