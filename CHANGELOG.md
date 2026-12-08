# CHANGELOG

## 0.1.0 (개발 중)

- 프로젝트 골격 : 서버 생명주기, `/health/check`, 의존 규칙 검사
- M2 저장소 계층과 최소 수집 : SQLite 저장소(마이그레이션, 집계 반영), Litestream 복원·복제와 GCS/파일 작성 권한(임대), 히트 버퍼와 플러시, `/count`, 종료 순서(HTTP → 히트 → 저장소)
- M5 관리·조회 API : 관리자 로그인(`licnt-tool hash-password`), 사이트 관리, 통계 조회, `/counter`. 시험 사이트 설정(`TEST_SITE_*`)은 제거. 배포는 `APP_STAGE=prod` 와 Secret Manager 의 비밀 이름이 필요
- M6 기본 관리자 화면 : 로그인, 사이트 목록·추가·설정, 사이트 통계(기간, 추이, 순위, 경로 필터). 화면 파일은 서버가 제공
- M7 이벤트, 캠페인, 수집 제외 : 클릭 이벤트, 캠페인 집계, 허용 도메인·`localhost`·IP 대역 제외, 자신의 브라우저 제외. 사이트 설정과 통계 화면에 반영
- M8 API 토큰, 통계 API, CSV 내보내기 : 토큰 발급·폐기 화면과 API, 토큰으로 통계 조회, CSV 내려받기. DB 마이그레이션 3 (`api_token`)
