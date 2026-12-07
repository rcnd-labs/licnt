#!/usr/bin/env bash
# 이미지를 Artifact Registry 에 올리고 Cloud Run 서비스를 배포한다. (make deploy)
# GCP 리소스를 만들거나 비용이 생기므로 실행 전에 내용을 확인한다. 비밀값은 넣지 않는다.
#
# 필수 환경변수
#   GCP_PROJECT      프로젝트 ID
#   GCP_REGION       Cloud Run 리전 (버킷과 같은 리전이어야 한다)
#   AR_REPO          Artifact Registry 저장소 이름
#   SERVICE          Cloud Run 서비스 이름
#   SERVICE_ACCOUNT  서비스 계정 이메일 (복제 버킷에만 권한이 있는 전용 계정)
#   REPLICA_URL      복제본 위치 (gs://버킷/경로)
# 선택 환경변수
#   MEMORY (기본 1Gi), CPU (기본 1), MAX_INSTANCES (기본 1), EXTRA_ENV (쉼표로 구분한 KEY=VALUE)
#   DRY_RUN=1        명령을 출력만 한다
set -euo pipefail

: "${GCP_PROJECT:?}" "${GCP_REGION:?}" "${AR_REPO:?}" "${SERVICE:?}" "${SERVICE_ACCOUNT:?}" "${REPLICA_URL:?}"
MEMORY="${MEMORY:-1Gi}"; CPU="${CPU:-1}"; MAX_INSTANCES="${MAX_INSTANCES:-1}"

root="$(cd "$(dirname "$0")/.." && pwd)"
tag="$(cat "$root/bin/dist/VERSION")"
image="${GCP_REGION}-docker.pkg.dev/${GCP_PROJECT}/${AR_REPO}/${SERVICE}:${tag}"

run() { echo "+ $*"; [ "${DRY_RUN:-}" = "1" ] || "$@"; }

run docker build --platform linux/amd64 -t "$image" "$root/bin/dist"
run docker push "$image"

env_vars="REPLICA_URL=${REPLICA_URL}"
[ -n "${EXTRA_ENV:-}" ] && env_vars="${env_vars},${EXTRA_ENV}"

# 최대 인스턴스 1: 작성 권한이 하나뿐이라 둘 이상이면 두 번째는 반영하지 못한다.
run gcloud run deploy "$SERVICE" \
  --project "$GCP_PROJECT" --region "$GCP_REGION" \
  --image "$image" \
  --service-account "$SERVICE_ACCOUNT" \
  --memory "$MEMORY" --cpu "$CPU" \
  --min-instances 0 --max-instances "$MAX_INSTANCES" \
  --set-env-vars "$env_vars" \
  --allow-unauthenticated
echo "배포 요청 완료: $SERVICE ($tag)"
