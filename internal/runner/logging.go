package runner

import (
	"log/slog"
	"os"

	"github.com/rcnd-labs/rcnd-common/apps"
	"github.com/rcnd-labs/rcnd-common/logs"
)

// envCloudRunService 는 Cloud Run 이 컨테이너에 넣는 환경변수이다.
const envCloudRunService = "K_SERVICE"

// loggerInitializer 는 Cloud Run 에서는 Cloud Logging 이 읽는 JSON 을, 그 밖에서는 텍스트를 쓰게 한다.
func loggerInitializer() apps.LoggerInitHandler {
	if os.Getenv(envCloudRunService) == "" {
		return apps.DefaultLoggerInitializer()
	}
	init := apps.DefaultLoggerInitializer(logs.WithConsoleJSON(), logs.WithReplaceAttr(cloudLogging))
	return func(conf *apps.BaseAppConf) error {
		// 라이브러리(Litestream)가 표준 slog 로 남기는 로그도 같은 형식으로 둔다.
		slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{ReplaceAttr: cloudLogging})))
		return init(conf)
	}
}

// cloudLogging 은 slog 의 필드를 Cloud Logging 의 이름(severity, message)으로 바꾼다.
func cloudLogging(groups []string, a slog.Attr) slog.Attr {
	if len(groups) != 0 {
		return a
	}
	switch a.Key {
	case slog.LevelKey:
		level, ok := a.Value.Any().(slog.Level)
		if !ok {
			return a
		}
		severity := level.String()
		switch level {
		case slog.LevelWarn:
			severity = "WARNING"
		case logs.LevelAPI:
			severity = "NOTICE"
		}
		return slog.String("severity", severity)
	case slog.MessageKey:
		return slog.String("message", a.Value.String())
	}
	return a
}
