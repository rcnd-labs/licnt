# CHANGELOG

## 0.5.0 (2026-12-30)

- 첫 공개 버전 0.5.0 : 상용 서비스(2026-12-16 배포)에서 안정화를 마친 상태를 공개한다. `CONTRIBUTING.md` 추가, 실험 코드(`experiments/m1`)는 삭제(이력에는 남음)
- 공개 준비 : MIT 라이선스(`LICENSE`), `SECURITY.md`, README 의 기여·보안·라이선스 안내를 추가. API 규격의 서버 주소를 자리표시자로 바꿈
- CI : GitHub Actions 에서 PR 과 `main` 푸시마다 `make check`, `make fix-check` 를 실행한다 (`.github/workflows/ci.yml`)
- 프로젝트 골격 : 서버 생명주기, `/health/check`, 의존 규칙 검사
- M2 저장소 계층과 최소 수집 : SQLite 저장소(마이그레이션, 집계 반영), Litestream 복원·복제와 GCS/파일 작성 권한(임대), 히트 버퍼와 플러시, `/count`, 종료 순서(HTTP → 히트 → 저장소)
- M5 관리·조회 API : 관리자 로그인(`licnt-tool hash-password`), 사이트 관리, 통계 조회, `/counter`. 시험 사이트 설정(`TEST_SITE_*`)은 제거. 배포는 `APP_STAGE=prod` 와 Secret Manager 의 비밀 이름이 필요
- M6 기본 관리자 화면 : 로그인, 사이트 목록·추가·설정, 사이트 통계(기간, 추이, 순위, 경로 필터). 화면 파일은 서버가 제공
- M7 이벤트, 캠페인, 수집 제외 : 클릭 이벤트, 캠페인 집계, 허용 도메인·`localhost`·IP 대역 제외, 자신의 브라우저 제외. 사이트 설정과 통계 화면에 반영
- M8 API 토큰, 통계 API, CSV 내보내기 : 토큰 발급·폐기 화면과 API, 토큰으로 통계 조회, CSV 내려받기. DB 마이그레이션 3 (`api_token`)
- 사이트 설정 화면에 통계 API 에 쓰는 사이트 ID 와 복사 버튼을 표시
- 보관 기간이 지난 시간·일 집계를 플러시와 함께 삭제 (누적 카운터는 유지)
- 의존 : `rcnd-common` 이 `rcnd-go` 로 이름이 바뀌어 모듈 경로를 `github.com/rcnd-labs/rcnd-go`, 버전을 v0.10.0 으로 올린다 (코드 동작 변경 없음)
- 시스템 상태 화면과 `GET /v1/admin/storage`, DB 크기 경고 기준 `STORE_MAX_SIZE_MB`(기본 150)
- 설정 화면의 보관 기간(줄이면 확인)과 사이트 삭제(이름 입력)
- 휴대 기기의 머리줄 메뉴와 통계 화면의 `⋯` 메뉴
- M10 배포·복구 : `licnt-tool restore`(지정 시점 복원), `licnt-tool publish`(새 복제본 위치에 올리기), `deploy/rollback.sh`, 설치·운영 문서 `deploy/README.md`. `deploy.sh` 는 배포 뒤 트래픽을 최신 리비전으로 되돌림
- M11 상세 보관 기간 `STATS_DETAIL_RETENTION_DAYS`(기본 90) : 지난 시간 집계는 일 단위로 합치고 페이지별 항목 집계는 삭제 (**되돌릴 수 없음**). 집계 정리는 사이트마다 하루 한 번. DB 마이그레이션 4 (`site` 에 `site_no`·`cleaned_day`·`detail_from` 추가, 경로·항목 값을 사전 테이블 `path_dic`·`dim_value_dic` 의 번호로 저장하도록 집계 테이블을 다시 만듦, 색인 `dim_stat_site_day`·`page_stat_site_hour` 제거) — 배포 뒤에는 이전 버전으로 롤백할 수 없음. 성능 확인 도구 `cmd/licnt-load`
- 항목 값(유입 경로, 캠페인 등)의 가짓수 상한 `COLLECT_MAX_VALUES_PER_DAY`(기본 500, 사이트·날짜·종류별). 넘는 새 값은 `(other)`(화면에는 "(기타)")로 합산
- M13 월별 보관 : 끝난 지 3일이 지난 달의 상세 집계(시간 집계, 항목 집계, 사이트 이름·도메인·시간대)를 월마다 SQLite 파일 `<archive.url>/<YYYY-MM>.db` 로 저장하고(이미 있으면 덮어쓰지 않음), **보관에 성공한 달만 합치고 지운다**. 위치는 `ARCHIVE_URL`(비우면 `REPLICA_URL` + `-archive`, `off` 이면 보관하지 않고 바로 정리). 보관 기록 `archive` 테이블(DB 마이그레이션 5). `licnt-tool archive list|get`
- 종료할 때 복제할 변경이 없으면(작성 권한이 남아 있어도) 마지막 복제를 하지 않는다. Litestream 0.5.20 은 동기화한 적 없는 DB 를 닫을 때 DB 전체를 올리기 때문이다. (작업 공간의 다른 프로젝트가 0.5.20 을 요구해 licnt 도 0.5.20 으로 빌드된다)
- 빌드 : `rcnd-common` 을 `go.work` 대신 `go.mod` 의 `require`(v0.9.0)로 참조한다. `Makefile` 이 `GOWORK=off` 로 빌드하고 `make check` 에 `go.mod` 의 `replace` 검사를 더했다. 배포 이미지의 빌드 버전에는 `rcnd-common` 의 커밋 대신 모듈 버전이 들어간다. 동작 변경은 없다
- HTTP 인터페이스 규격 `api/licnt.loft.yml` 추가 (OpenAPI 3.0, SpecLoft Editor 에서 열 수 있음). 동작 변경은 없다
