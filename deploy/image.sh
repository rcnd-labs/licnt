#!/usr/bin/env bash
# 리눅스 정적 바이너리와 배포 폴더(bin/dist)를 만든다. (make image)
# 빌드 버전에 licnt 와 rcnd-common 의 git 커밋을 넣는다. 커밋하지 않은 변경이 있으면 실패한다.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
common="$(cd "$root/../rcnd-common" && pwd)"

for d in "$root" "$common"; do
  if [ -n "$(git -C "$d" status --porcelain)" ]; then
    echo "커밋하지 않은 변경이 있다: $d" >&2
    exit 1
  fi
done

lic="$(git -C "$root" rev-parse --short HEAD)"
com="$(git -C "$common" rev-parse --short HEAD)"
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
