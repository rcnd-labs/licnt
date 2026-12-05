# rcnd-licnt

쿠키를 쓰지 않는 경량 웹 방문 분석 서비스입니다. Cloud Run + SQLite + Litestream 을 대상으로 합니다.

현재는 프로젝트 골격 단계이며 `/health/check` 만 제공합니다.

## 개발

`github.com/gtcheols/rcnd-common` 은 rcnd 루트의 `go.work` 로 해석합니다. `go.mod` 에 `require` 를 두지 않으며, 다른 의존성은 `GOWORK=off go get` 으로 추가합니다.

```sh
# rcnd 루트에서 한 번
go work use ./rcnd-licnt

# rcnd-licnt 에서
make check    # build, vet, gofmt 검사, test (의존 규칙 포함)
make run      # 로컬 실행 (기본 포트 8080)
curl http://localhost:8080/health/check
```

## 설정

| 항목 | 방법 | 기본값 |
|---|---|---|
| 포트 | 환경변수 `PORT`, `config/app.yaml` 의 `server.port` | 8080 |
| 실행 환경 | 환경변수 `APP_STAGE` | `local` |
| 종료 마감 | 환경변수 `APP_SHUTDOWN_TIMEOUT` | `8s` |
| 파일 로그 경로 | 환경변수 `APP_LOG_BASE_PATH` | 없음 (콘솔만) |

## 구조

```
cmd/licnt            서버 진입점
internal/runner      앱 생명주기, 의존성 조립
internal/server      HTTP
internal/base        설정 등 가장 아래 계층
internal/archtest    의존 규칙 검사
```
