# CHANGELOG

## 0.1.0 (개발 중)

- 프로젝트 골격 : 서버 생명주기, `/health/check`, 의존 규칙 검사
- M2 저장소 계층과 최소 수집 : SQLite 저장소(마이그레이션, 집계 반영), Litestream 복원·복제와 GCS/파일 작성 권한(임대), 히트 버퍼와 플러시, `/count`, 종료 순서(HTTP → 히트 → 저장소)
