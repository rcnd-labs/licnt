# 상위 go.work 를 무시한다. rcnd-common 은 go.mod 의 require(태그된 버전)로 참조한다.
export GOWORK := off

APP := licnt
CMD := ./cmd/$(APP)

.PHONY: web web-check help build run test vet fmt fmt-check no-replace check fix-check dist image deploy clean

help:
	@echo "targets: web build run test vet fmt check fix-check dist image deploy clean"
	@echo "run ARGS: make run ARGS=\"--help\""

# 관리자 화면과 count.js 를 frontend/dist 에 만든다. 바이너리에 담으므로 build, run 앞에 실행한다.
web: frontend/node_modules
	cd frontend && npm run build

frontend/node_modules: frontend/package.json frontend/package-lock.json
	cd frontend && npm ci
	@touch frontend/node_modules

web-check: web
	cd frontend && npm run typecheck && npm test

build: web
	go build -o bin/ ./cmd/...

run: web
	go run $(CMD) $(ARGS)

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -l -w .

fmt-check:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "gofmt 필요:"; echo "$$out"; exit 1; fi

# go.mod 에 replace 가 있으면 실패한다. (rcnd-common 을 함께 고칠 때는 커밋하지 않는 go.local.mod 에 둔다)
no-replace:
	@if grep -Eq '^[[:space:]]*replace[[:space:]]|^replace[[:space:](]' go.mod; then echo "go.mod 에 replace 가 있다"; exit 1; fi

# build + vet + gofmt 검사 + replace 검사 + test (의존 규칙 검사 포함) + 화면의 타입 검사, test, count.js 크기 검사
check: build vet fmt-check no-replace test web-check

# go fix 로 고칠 부분이 있는지 확인만 한다. (마일스톤을 마칠 때마다 실행)
fix-check:
	@out="$$(go fix -diff ./...)"; if [ -n "$$out" ]; then echo "$$out"; exit 1; fi

# 리눅스 정적 바이너리를 bin/dist 에 만든다. 이미지에는 복사만 한다. 커밋하지 않은 변경이 있으면 실패한다.
dist image:
	deploy/image.sh

# 이미지를 올리고 Cloud Run 에 배포한다. GCP 리소스가 바뀌므로 환경변수를 확인한 뒤 실행한다. (deploy/deploy.sh 머리 주석)
deploy: image
	deploy/deploy.sh

clean:
	rm -rf bin frontend/dist/count.js frontend/dist/index.html frontend/dist/assets
