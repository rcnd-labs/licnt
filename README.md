# rcnd-licnt

쿠키를 쓰지 않는 경량 웹 방문 분석 서비스입니다. Cloud Run + SQLite + Litestream 을 대상으로 합니다.

현재(v0.2 진행 중)는 수집과 집계를 제공합니다.

- `GET /count.js` : 추적 스크립트입니다. `<script async src="https://<host>/count.js" data-site-code="SITE_CODE"></script>`
- `GET|POST /count` : 히트를 받아 메모리에 모았다가 DB 에 반영합니다. (GET 은 1x1 GIF, POST 는 204) 봇과 미리 읽기 요청은 세지 않습니다.
- 쿠키 없이 방문자 해시로 방문 수를 세고, 경로·유입 경로·브라우저·운영체제·화면 크기·언어로 집계합니다.
- `GET /health/check` : 복원이 끝나고 DB 에 접근할 수 있으면 200 입니다.
- 복제본(Litestream)에서 복원하고, 작성 권한(임대)을 가진 인스턴스만 씁니다. 복제본 URL 이 없으면 복제하지 않습니다.
- 조회 API, 관리 API, 인증, 관리자 화면은 아직 없습니다.

## 개발

`github.com/gtcheols/rcnd-common` 은 rcnd 루트의 `go.work` 로 해석합니다. `go.mod` 에 `require` 를 두지 않으며, 다른 의존성은 `GOWORK=off go get` 으로 추가합니다.

```sh
# rcnd 루트에서 한 번
go work use ./rcnd-licnt

# rcnd-licnt 에서
make check    # build, vet, gofmt 검사, test (의존 규칙 포함), count.js 테스트와 크기 검사 (Node 필요)
make run      # 로컬 실행 (기본 포트 8080, 복제 없음)
curl http://localhost:8080/health/check
```

시험 사이트를 만들어 수집해 보려면 환경변수로 줍니다. 종료(`Ctrl+C`)할 때 마지막 플러시를 합니다.

```sh
TEST_SITE_CODE=demo REPLICA_URL=file://$PWD/.replica make run
curl -i -A "Mozilla/5.0" "http://localhost:8080/count?site_code=demo&path=/post/1"   # curl 의 기본 User-Agent 는 봇으로 봅니다
```

## 설정

| 항목 | 방법 | 기본값 |
|---|---|---|
| 포트 | 환경변수 `PORT`, `config/app.yaml` 의 `server.port` | 8080 |
| 실행 환경 | 환경변수 `APP_STAGE` | `local` |
| 로컬 DB 파일 | 환경변수 `STORE_PATH` | 임시 디렉터리의 `licnt/licnt.db` |
| 복제본 위치 | 환경변수 `REPLICA_URL` (`gs://버킷/경로` 또는 파일 경로) | 없음 (복제하지 않음, `stage=prod` 에서는 필수) |
| 시험 사이트 | 환경변수 `TEST_SITE_CODE` (`prod` 에서는 만들지 않음) | 없음 |
| 종료 마감 | 환경변수 `APP_SHUTDOWN_TIMEOUT` | `8s` |
| 파일 로그 경로 | 환경변수 `APP_LOG_BASE_PATH` | 없음 (콘솔만) |

그 밖의 항목(작성 권한 TTL, 플러시 간격과 건수, 본문 상한)은 `config/app.yaml` 의 주석과 `.env.example` 을 봅니다.

## 구조

```
cmd/licnt            서버 진입점
internal/runner      앱 생명주기, 의존성 조립
frontend             count.js (npm 프로젝트)
internal/server      HTTP (수집, 상태 확인)
internal/service/hit 히트 검증, 버퍼, 플러시
internal/repository  데이터 접근의 입구 (읽기, 쓰기 직렬화, 작성 권한, 복원, 복제 확정)
internal/repository/store/sqlite     SQLite 저장소
internal/repository/replica          복제 계약, litestream(GCS·파일), noop
internal/base        설정, 모델, 시계 등 가장 아래 계층
internal/archtest    의존 규칙 검사
```
