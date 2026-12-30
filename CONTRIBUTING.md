# 기여 안내

licnt 에 관심을 가져 주셔서 감사합니다. 버그 신고, 문서 수정, 기능 제안과 코드 기여를 환영합니다. 이슈와 PR 은 한국어와 영어 모두 괜찮습니다. 개인이 운영하는 프로젝트라 답이 늦을 수 있습니다.

## 먼저 알아 둘 것

- **보안 취약점은 공개 이슈로 올리지 마세요.** [SECURITY.md](SECURITY.md) 의 비공개 신고를 이용해 주세요.
- licnt 는 쿠키를 쓰지 않고 방문자를 식별하지 않는 경량 방문 분석 서비스입니다. 방문자를 식별하거나 추적하는 기능은 만들지 않습니다.
- 범위가 큰 변경(새 기능, 구조 변경, 동작 변경)은 구현하기 전에 이슈로 먼저 의견을 나눠 주세요. 작은 버그 수정과 문서 수정은 바로 PR 을 올려도 됩니다.

## 개발 환경

필요한 것은 Go 1.27 이상과 Node.js(관리자 화면 빌드)입니다. `rcnd-go` 는 `go.mod` 에 `require`(태그된 버전)로 있으므로 저장소만 clone 하면 바로 빌드됩니다. `Makefile` 이 `GOWORK=off` 로 상위 폴더의 `go.work` 를 무시합니다.

```sh
git clone https://github.com/rcnd-labs/licnt.git && cd licnt
make build      # 관리자 화면(frontend/, Vue 3 + Vuetify)을 빌드해 licnt 에 담고 bin/ 에 만든다
make check      # 빌드, vet, gofmt, replace 검사, 테스트(의존 규칙 포함), 화면 타입 검사와 테스트, count.js 크기 검사
make fix-check  # go fix 로 고칠 부분이 있으면 실패한다
make run        # 로컬 실행 (기본 포트 8080, 복제 없음)
```

- `go.mod` 를 직접 고치는 명령(`go get`, `go mod tidy`)은 `GOWORK=off` 를 붙여 실행해 주세요. (`make` 대상은 이미 `GOWORK=off` 로 실행합니다)
- `go.mod` 에는 `replace` 를 두지 않습니다. `make check` 의 `no-replace` 검사가 `replace` 줄이 있으면 실패시킵니다.
- **`rcnd-go` 를 함께 고칠 때** : 커밋하지 않는 `go.local.mod` 에 `replace` 를 두고 `go build -modfile=go.local.mod ./...` 로 빌드합니다. 이 파일은 커밋하지 않습니다.
- 로그인과 로컬 복제까지 해 보는 방법은 [README](README.md) 의 "개발"을 봅니다.

## 풀 리퀘스트

1. 이슈에서 의견을 나눈 뒤(작은 수정은 생략) `main` 에서 브랜치를 만듭니다. 이름은 `feature/<주제>` 를 권합니다.
2. 변경한 코드에 맞는 테스트를 함께 추가합니다.
3. `make check` 와 `make fix-check` 가 통과해야 합니다. CI 가 같은 검사를 실행하며, 통과해야 병합할 수 있습니다.
4. 사용자에게 보이는 변경은 [CHANGELOG.md](CHANGELOG.md) 에 한 줄을 추가합니다. API 가 바뀌면 [api/licnt.loft.yml](api/licnt.loft.yml) 도 함께 고칩니다.
5. PR 은 `main` 기준으로 올립니다. 병합은 merge 커밋으로 합니다.

## 라이선스

기여한 내용은 이 저장소와 같은 [MIT 라이선스](LICENSE)로 배포됩니다.
