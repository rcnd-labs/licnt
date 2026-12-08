#!/usr/bin/env bash
# 트래픽을 이전 리비전으로 돌린다. 인자 없이 실행하면 리비전 목록만 보여 준다. (조회)
#   deploy/rollback.sh              목록
#   deploy/rollback.sh <리비전>     그 리비전으로 되돌린다
# 필수 환경변수: GCP_PROJECT, GCP_REGION, SERVICE.  DRY_RUN=1 이면 바꾸는 명령을 출력만 한다.
# DB 스키마가 올라간 배포는 되돌릴 수 없다. 이전 버전이 새 스키마를 만나면 기동하지 않는다. (deploy/README.md)
set -euo pipefail
: "${GCP_PROJECT:?}" "${GCP_REGION:?}" "${SERVICE:?}"

if [ $# -eq 0 ]; then
  gcloud run revisions list --service "$SERVICE" --project "$GCP_PROJECT" --region "$GCP_REGION" \
    --format='table(metadata.name, metadata.creationTimestamp, spec.containers[0].image.basename(), status.conditions[0].status)'
  exit 0
fi

run() { echo "+ $*"; [ "${DRY_RUN:-}" = "1" ] || "$@"; }
run gcloud run services update-traffic "$SERVICE" --project "$GCP_PROJECT" --region "$GCP_REGION" --to-revisions "$1=100"
