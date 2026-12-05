# M1 저장 구조 선행 실험 (로컬)

Litestream 을 라이브러리로 내장해, 배경 작업 없이 요청 안에서만 복원·동기화·정리를 할 수 있는지 파일 복제본으로 확인한다.
실험 코드이며 제품 코드로 옮기지 않는다. 결과와 결정은 plan 저장소의 `licnt/v1/milestones/v0.1.md` 에 기록한다.

별도 모듈이다. `rcnd/` 의 `go.work` 에 넣지 않으며 `make check` 대상이 아니다.

```bash
cd experiments/m1
GOWORK=off go test -count=1 -v .
GOWORK=off go test -count=1 -v -run RestartBySize . # LAB_MB=200 처럼 DB 크기를 준다
LAB_VERBOSE=1 GOWORK=off go test -count=1 -v .      # Litestream 로그를 본다
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOWORK=off go build -o /dev/null ./buildcheck
```

| 번호 | 테스트 | 확인 내용 |
|---|---|---|
| E1 | `TestExplicitSyncOnly` | 동기화를 부를 때만 업로드, 복원 결과 일치 |
| E2 | `TestRestartCycles` | 재기동을 반복하며 이어 쓰기, 재기동 후 첫 동기화의 크기 |
| E3 | `TestCloseSyncs` | 종료할 때 마지막 동기화 |
| E4 | `TestKill` | 강제 종료 후 복원 |
| E5 | `TestReplicaFailure` | 업로드 실패·지연과 기한 |
| E6 | `TestRestoreErrors` | 복제본 없음과 복원 실패의 구분 |
| E7 | `TestMaintenance` | 압축, 스냅샷, 보관 정리를 직접 호출, 작업 횟수 |
| E8 | `TestTwoWriters` | 작성 권한 없이 두 인스턴스가 쓸 때 |
| E9 | `TestIdleRestart` | 쓰지 않은 인스턴스의 업로드 |
| E10 | `TestCheckpointSoak` | 오래 이어 쓸 때 전체 재업로드 여부 |
| E11 | `TestRestartBySize` | DB 크기별 재기동 비용 |
| E12 | `TestChangedByTXID` | 복원한 뒤 복제본이 바뀌었는지 판정 |
| E13 | `TestMissingHead` | 손상된 복제본이 "복제본 없음"으로 보이는 경우 |
