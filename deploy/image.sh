#!/usr/bin/env bash
# 리눅스 정적 바이너리와 배포 폴더(bin/dist)를 만든다. (make image)
# 빌드 버전에 licnt 의 git 커밋과 rcnd-common 의 모듈 버전(go.mod 의 require)을 넣는다. licnt 에 커밋하지 않은 변경이 있으면 실패한다.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
export GOWORK=off   # 상위 go.work 를 무시한다 (rcnd-common 은 go.mod 의 require)

if [ -n "$(git -C "$root" status --porcelain)" ]; then
  echo "커밋하지 않은 변경이 있다: $root" >&2
  exit 1
fi

lic="$(git -C "$root" rev-parse --short HEAD)"
com="$(cd "$root" && go list -m -f '{{.Version}}' github.com/rcnd-labs/rcnd-common)"
build="licnt-${lic}+common-${com}"

out="$root/bin/dist"
rm -rf "$out" && mkdir -p "$out"
make -C "$root" web
(cd "$root" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath -tags timetzdata \
  -ldflags "-s -w -X main.build=${build}" -o "$out/licnt" ./cmd/licnt)
cp "$root/deploy/Dockerfile" "$out/Dockerfile"
echo "$lic-$com" > "$out/VERSION"
echo "build=${build}"
