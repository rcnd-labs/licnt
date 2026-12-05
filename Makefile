APP := licnt
CMD := ./cmd/$(APP)

.PHONY: help build run test vet fmt fmt-check check fix-check clean

help:
	@echo "targets: build run test vet fmt check fix-check clean"
	@echo "run ARGS: make run ARGS=\"--help\""

build:
	go build -o bin/ ./cmd/...

run:
	go run $(CMD) $(ARGS)

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -l -w .

fmt-check:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "gofmt 필요:"; echo "$$out"; exit 1; fi

# build + vet + gofmt 검사 + test (의존 규칙 검사 포함)
check: build vet fmt-check test

# go fix 로 고칠 부분이 있는지 확인만 한다. (마일스톤을 마칠 때마다 실행)
fix-check:
	@out="$$(go fix -diff ./...)"; if [ -n "$$out" ]; then echo "$$out"; exit 1; fi

clean:
	rm -rf bin
