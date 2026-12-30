# licnt

[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

쿠키를 쓰지 않는 경량 웹 방문 분석 서비스입니다. Cloud Run + SQLite + Litestream 을 대상으로 합니다.
(English: a lightweight, cookie-less web visit counter for Cloud Run, backed by SQLite replicated with Litestream. Docs are in Korean.)

수집, 집계, 관리·조회 API 와 관리자 화면을 제공합니다. 개인이 운영하는 프로젝트로, 이미 상용에서 쓰고 있습니다.

- `GET /count.js` : 추적 스크립트입니다. `<script async src="https://<host>/count.js" data-site-code="SITE_CODE"></script>`
- `GET|POST /count` : 히트를 받아 메모리에 모았다가 DB 에 반영합니다. (GET 은 1x1 GIF, POST 는 204) 봇과 미리 읽기 요청은 세지 않습니다.
- 쿠키 없이 방문자 해시로 방문 수를 세고, 경로·유입 경로·브라우저·운영체제·화면 크기·언어로 집계합니다.
- `GET /health/check` : 복원이 끝나고 DB 에 접근할 수 있으면 200 입니다.
- 복제본(Litestream)에서 복원하고, 작성 권한(임대)을 가진 인스턴스만 씁니다. 복제본 URL 이 없으면 복제하지 않습니다.
- `GET /counter?site_code=..&path=..` : 오늘·누적의 페이지뷰와 방문 수입니다. 카운터를 공개한 사이트만 응답하며 히트를 기록하지 않습니다.
- `/v1/auth/login`, `/v1/admin/sites`, `/v1/sites/{siteId}...` : 관리자 로그인(세션 쿠키), 사이트 관리, 통계 조회입니다.
- `/` : 관리자 화면(Vue 3, Vuetify 4)입니다. 로그인, 사이트 목록·통계·설정을 봅니다.
- 클릭 이벤트(`data-licnt-event="이름"`), 캠페인(`utm_campaign`, `utm_source`, `ref`), 수집 제외(허용 도메인, `localhost`, IP 대역, 주소 끝 `#licnt-ignore` 로 자신의 브라우저)를 지원합니다.
- API 토큰(`/tokens` 화면에서 발급, `Authorization: Bearer`)으로 해당 사이트의 통계를 조회하고, 통계 화면에서 CSV 를 내려받을 수 있습니다.
- 보관 기간이 지난 통계를 지우고, 시스템 상태 화면에서 DB 크기와 복제 상태를 봅니다.

설치, 배포, 롤백, 복원은 [deploy/README.md](deploy/README.md) 를 봅니다.

HTTP 인터페이스 규격은 [api/licnt.loft.yml](api/licnt.loft.yml) 입니다. OpenAPI 3.0 문서이며 SpecLoft Editor 에서 열 수 있습니다.

## 개발

`github.com/rcnd-labs/rcnd-go` 은 `go.mod` 의 `require`(태그된 버전)로 참조합니다. `go.work` 와 `replace` 는 쓰지 않으며, `Makefile` 이 `GOWORK=off` 로 상위 `go.work` 를 무시하고 `make check` 가 `go.mod` 의 `replace` 를 막습니다. 의존성은 `GOWORK=off go get` 으로 추가합니다. `rcnd-go` 을 함께 고칠 때만 커밋하지 않는 `go.local.mod`(`replace` 포함)를 두고 `go build -modfile=go.local.mod` 로 빌드합니다.

```sh
make check    # build, vet, gofmt 검사, test (의존 규칙 포함), 화면 타입 검사와 테스트, count.js 크기 검사 (Node 필요)
make run      # 로컬 실행 (기본 포트 8080, 복제 없음)
curl http://localhost:8080/health/check
```

관리자 비밀번호 해시와 세션 키를 `.env` 에 두면 로그인할 수 있습니다. (없으면 로그인만 꺼집니다) 종료(`Ctrl+C`)할 때 마지막 플러시를 합니다.

```sh
make build
cp .env.example .env
bin/licnt-tool hash-password        # 출력한 해시를 .env 의 ADMIN_PASSWORD_HASH='...' 에 (작은따옴표)
openssl rand -base64 32             # ADMIN_SESSION_KEY='...' 에
REPLICA_URL=file://$PWD/.replica make run
```

브라우저에서 `http://localhost:8080/` 을 엽니다. 화면만 고칠 때는 서버를 띄운 채 `cd frontend && npm run dev` 를 씁니다.

API 로 사이트를 만들고 수집할 수도 있습니다.

```sh
curl -c .cookie -d '{"password":"<비밀번호>"}' http://localhost:8080/v1/auth/login
curl -b .cookie -d '{"name":"demo","domain":"localhost:8081","timezone":"Asia/Seoul","counter_enabled":true}' \
  http://localhost:8080/v1/admin/sites                 # 응답의 site_code, site_id 를 씁니다
curl -i -A "Mozilla/5.0" "http://localhost:8080/count?site_code=<site_code>&path=/post/1"   # curl 의 기본 User-Agent 는 봇으로 봅니다
curl "http://localhost:8080/counter?site_code=<site_code>"
curl -b .cookie http://localhost:8080/v1/sites/<site_id>/summary
```

## 설정

| 항목 | 방법 | 기본값 |
|---|---|---|
| 포트 | 환경변수 `PORT`, `config/app.yaml` 의 `server.port` | 8080 |
| 실행 환경 | 환경변수 `APP_STAGE` | `local` |
| DB 크기 경고 기준(MB) | 환경변수 `STORE_MAX_SIZE_MB` | `150` |
| 시간 단위·페이지별 항목 통계를 남기는 일수 | 환경변수 `STATS_DETAIL_RETENTION_DAYS` | `90` |
| 항목 값(유입 경로 등)의 날짜·종류별 가짓수 상한 | 환경변수 `COLLECT_MAX_VALUES_PER_DAY` | `500` |
| 로컬 DB 파일 | 환경변수 `STORE_PATH` | 임시 디렉터리의 `licnt/licnt.db` |
| 복제본 위치 | 환경변수 `REPLICA_URL` (`gs://버킷/경로` 또는 파일 경로) | 없음 (복제하지 않음, `stage=prod` 에서는 필수) |
| 월별 보관 파일 위치 | 환경변수 `ARCHIVE_URL` (`gs://버킷/경로`, `file://디렉터리`, `off`) | `REPLICA_URL` 뒤에 `-archive` (복제하지 않으면 보관하지 않음) |
| 서비스 주소 | 환경변수 `SERVER_BASE_URL` (설치 코드, 출처 확인) | 요청의 주소 |
| 관리자 비밀값 | 환경변수 `ADMIN_PASSWORD_HASH`, `ADMIN_SESSION_KEY` (32바이트 이상) | 없음 (로그인 불가, `stage=prod` 에서는 필수) |
| 종료 마감 | 환경변수 `APP_SHUTDOWN_TIMEOUT` | `8s` |
| 파일 로그 경로 | 환경변수 `APP_LOG_BASE_PATH` | 없음 (콘솔만) |

그 밖의 항목(작성 권한 TTL, 플러시 간격과 건수, 본문 상한)은 `config/app.yaml` 의 주석과 `.env.example` 을 봅니다.

## 구조

```
cmd/licnt            서버 진입점
cmd/licnt-tool       운영 도구 (hash-password, restore, publish)
internal/runner      앱 생명주기, 의존성 조립
frontend             관리자 화면(src)과 count.js (npm 프로젝트)
internal/server      HTTP (관리자 화면 파일, 수집, 카운터, 관리·통계 API, 상태 확인)
internal/service     hit(검증, 버퍼, 플러시), stats(통계·카운터), admin(사이트), auth(비밀번호, 세션)
internal/repository  데이터 접근의 입구 (읽기, 쓰기 직렬화, 작성 권한, 복원, 복제 확정)
internal/repository/store/sqlite     SQLite 저장소
internal/repository/replica          복제 계약, litestream(GCS·파일), noop
internal/base        설정, 모델, 시계 등 가장 아래 계층
internal/archtest    의존 규칙 검사
```

## 기여와 보안, 라이선스

- 기여 : [CONTRIBUTING.md](CONTRIBUTING.md) 를 참고해 주세요. 이슈와 PR 은 한국어와 영어 모두 괜찮습니다. 개인 프로젝트라 답이 늦을 수 있습니다.
- 보안 : 취약점은 공개 이슈로 올리지 말고 [SECURITY.md](SECURITY.md) 의 비공개 신고를 이용해 주세요.
- 라이선스 : [MIT](LICENSE) 입니다. 의존 라이브러리의 라이선스는 `go.mod` 와 `frontend/package.json` 에 있는 각 패키지를 따릅니다.
