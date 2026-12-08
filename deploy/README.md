# 설치와 운영

명령은 `rcnd-licnt` 디렉터리에서 실행합니다. **GCP 에 리소스를 만들거나 바꾸는 명령은 비용이 생길 수 있습니다.**

## 필요한 것

- 결제 계정이 연결된 GCP 프로젝트 (예산 알림 권장)
- `gcloud`(로그인 `gcloud auth login`), Docker(buildx), Go, Node.js, `openssl`
- 같은 상위 디렉터리의 `rcnd-common` 과 rcnd 루트의 `go.work` (`../README.md` 의 "개발")

## 새 환경에 설치

처음 한 번만 합니다.

> zsh(macOS 기본)에서 `#` 주석이 있는 줄을 붙여 넣으려면 먼저 `setopt interactivecomments` 를 실행합니다.

### 1. 환경값 정하기

```sh
cp deploy/env.example deploy/env.sh
```

`deploy/env.sh` 를 편집기로 열어 값을 바꿉니다. `GCP_PROJECT` 만 이미 있는 프로젝트의 ID 이고, 나머지는 **앞으로 만들 리소스에 붙일 이름**을 직접 정하는 것입니다.

| 값 | 뜻 | 정하는 법 |
|---|---|---|
| `GCP_PROJECT` | 사용할 GCP 프로젝트 ID | `gcloud projects list` 의 `PROJECT_ID` |
| `GCP_REGION` | 서비스와 버킷의 리전 | 그대로 두어도 됩니다 |
| `AR_REPO` | 이미지 저장소 이름 | 새 이름. 이미 있는 저장소를 쓰면 아래의 `repositories create` 는 건너뜁니다 |
| `SERVICE` | Cloud Run 서비스 이름 | 새 이름. 이미 있는 이름이면 **그 서비스를 덮어씁니다** |
| `SERVICE_ACCOUNT` | 서비스가 쓸 계정 | `@` 앞의 이름만 정합니다 (영문 소문자·숫자·`-`, 6~30자) |
| `BUCKET` | 복제본 버킷 | 전 세계에서 하나뿐인 이름 (프로젝트 ID 를 앞에 붙이면 됩니다) |
| `REPLICA_URL` | 버킷 안의 복제본 경로 | 그대로 두어도 됩니다 |
| `..._SECRET` | Secret Manager 의 비밀 이름 | 새 이름. **비밀번호 값이 아닙니다** |

### 2. 리소스 만들기

터미널을 새로 열면 `source deploy/env.sh` 를 다시 실행합니다.

```sh
source deploy/env.sh
gcloud config set project "$GCP_PROJECT"

gcloud services enable run.googleapis.com artifactregistry.googleapis.com secretmanager.googleapis.com storage.googleapis.com
gcloud artifacts repositories create "$AR_REPO" --repository-format=docker --location="$GCP_REGION"
gcloud auth configure-docker "${GCP_REGION}-docker.pkg.dev"

# 복제 버킷: 서비스와 같은 리전, 비공개, soft delete 끔 (지운 솔트가 남지 않게)
gcloud storage buckets create "gs://${BUCKET}" --location="$GCP_REGION" \
  --uniform-bucket-level-access --public-access-prevention --soft-delete-duration=0

# 전용 서비스 계정: 이 버킷에만 쓸 수 있다
gcloud iam service-accounts create "${SERVICE_ACCOUNT%%@*}"
gcloud storage buckets add-iam-policy-binding "gs://${BUCKET}" \
  --member="serviceAccount:${SERVICE_ACCOUNT}" --role=roles/storage.objectAdmin
```

### 3. 비밀값 넣기

관리자 비밀번호 해시와 세션 키를 Secret Manager 에 둡니다. 첫 명령에서 묻는 비밀번호가 새 서비스의 로그인 비밀번호입니다. 값은 파일이나 명령줄에 남기지 않습니다.

```sh
go build -o bin/ ./cmd/licnt-tool
bin/licnt-tool hash-password | tr -d '\n' | gcloud secrets create "$ADMIN_PASSWORD_HASH_SECRET" --data-file=-
openssl rand -base64 32 | tr -d '\n' | gcloud secrets create "$ADMIN_SESSION_KEY_SECRET" --data-file=-
for s in "$ADMIN_PASSWORD_HASH_SECRET" "$ADMIN_SESSION_KEY_SECRET"; do
  gcloud secrets add-iam-policy-binding "$s" --member="serviceAccount:${SERVICE_ACCOUNT}" --role=roles/secretmanager.secretAccessor
done
```

## 배포

`rcnd-licnt` 와 `rcnd-common` 에 커밋하지 않은 변경이 없어야 합니다.

```sh
source deploy/env.sh
DRY_RUN=1 make deploy   # 이미지를 만들고, 실행할 명령을 확인만 한다
make deploy
```

끝나면 출력된 서비스 주소의 `/health/check` 가 200 인지 보고, `/` 에서 로그인해 사이트를 추가합니다.

## 롤백

```sh
source deploy/env.sh
deploy/rollback.sh              # 리비전 목록 (만든 시각으로 고른다)
deploy/rollback.sh <리비전>
```

- 다음 `make deploy` 는 트래픽을 다시 최신 리비전으로 보냅니다.
- **DB 스키마가 올라간 배포 앞으로는 되돌릴 수 없습니다.** 이전 버전은 새 스키마를 만나면 기동하지 않습니다. 이때는 고쳐서 다시 배포하거나, 아래 방법으로 업그레이드 전 시점을 복원합니다. 스키마 변경 여부는 `CHANGELOG.md` 의 "DB 마이그레이션"을 봅니다.

## 지정 시점 복원

실수로 지웠거나 잘못 바꾼 내용을 **그 전 시점으로 되돌립니다.** 복제본은 최근 72시간(`REPLICA_RETENTION`)을 보관합니다.

흐름: 과거 시점을 파일로 꺼냄 → 버킷의 새 폴더에 올림 → 서비스가 새 폴더를 보게 함. **기존 복제본은 지우거나 덮어쓰지 않습니다.**

### 1. 준비

```sh
gcloud auth application-default login   # 처음 한 번. 내 맥에서 버킷을 읽고 쓴다
source deploy/env.sh
go build -o bin/ ./cmd/licnt-tool
```

### 2. 과거 시점을 파일로 꺼내기 (서비스는 그대로)

되돌릴 시각을 정합니다. 한국 시간은 끝에 `+09:00` 을 붙입니다.

```sh
T=2026-12-08T15:00:00+09:00
bin/licnt-tool restore --replica "$REPLICA_URL" --at "$T" --out /tmp/restored.db
```

(선택) 올리기 전에 내용을 보려면 **사본**으로 로컬 서버를 띄워 `http://localhost:8080/` 을 봅니다. 로그인하려면 `.env` 에 로컬용 비밀값이 필요합니다. (`../README.md` 의 "개발")

```sh
cp /tmp/restored.db /tmp/check.db
STORE_PATH=/tmp/check.db REPLICA_URL= make run
```

### 3. 새 폴더에 올리고 서비스를 바꾸기

```sh
NEW="gs://${BUCKET}/restored-$(date +%Y%m%d-%H%M)"
bin/licnt-tool publish --db /tmp/restored.db --replica "$NEW"
gcloud run services update "$SERVICE" --project "$GCP_PROJECT" --region "$GCP_REGION" --update-env-vars "REPLICA_URL=$NEW"
gcloud run services update-traffic "$SERVICE" --project "$GCP_PROJECT" --region "$GCP_REGION" --to-latest   # 롤백한 적이 있어도 적용되게
echo "$NEW"
```

### 4. 마무리

- 서비스 화면에서 되돌린 내용을 확인합니다. 그 시점 뒤에 수집한 히트와 바꾼 설정은 없습니다.
- **`deploy/env.sh` 의 `REPLICA_URL` 을 새 폴더로 고칩니다. 고치지 않으면 다음 배포가 예전 복제본으로 돌아갑니다.**
- 파일에는 통계와 토큰 해시가 있으므로 지웁니다: `rm -f /tmp/restored.db /tmp/check.db`
- 예전 폴더는 문제가 없다고 판단한 뒤 직접 지웁니다.

## 비밀값 교체

```sh
bin/licnt-tool hash-password | tr -d '\n' | gcloud secrets versions add "$ADMIN_PASSWORD_HASH_SECRET" --data-file=-
make deploy    # 새 버전은 새 리비전이 시작할 때 읽는다
```

세션 키를 바꾸면 모든 로그인이 끊깁니다.
