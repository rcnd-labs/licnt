<!-- 등록(/sites/new)과 수정. 보관 기간을 줄이거나 삭제하면 확인을 받는다. -->
<script setup lang="ts">
import { mdiChevronLeft } from '@mdi/js'
import { computed, onBeforeUnmount, reactive, ref } from 'vue'
import { onBeforeRouteLeave, useRouter } from 'vue-router'
import { api, type SiteDetail, type SiteInput } from '../api'
import { ApiError, errorText } from '../api/client'
import InstallCode from '../components/InstallCode.vue'
import StateBlock from '../components/StateBlock.vue'
import { useLoad } from '../lib/load'
import NotFoundView from './NotFoundView.vue'

const props = defineProps<{ siteId?: string }>()
const router = useRouter()

const browserZone = Intl.DateTimeFormat().resolvedOptions().timeZone
const blank = {
  name: '', domain: '', timezone: browserZone, retention_days: '730', counter_enabled: false,
  restrict_domain: false, exclude_localhost: false, excluded_ips: '', // IP 대역은 한 줄에 하나
}
const form = reactive({ ...blank })
const original = ref({ ...blank })
const saved = ref<SiteDetail>() // 불러온 사이트, 또는 방금 등록한 사이트
const created = ref(false)
const busy = ref(false)
const failed = ref('')
const done = ref(false)

const timezones = computed(() => [...new Set(['UTC', browserZone, form.timezone, ...Intl.supportedValuesOf('timeZone')])])
const keys = ['name', 'domain', 'timezone', 'retention_days', 'counter_enabled', 'restrict_domain', 'exclude_localhost', 'excluded_ips'] as const
const value = (k: (typeof keys)[number]) => {
  if (k === 'excluded_ips') return form[k].split('\n').map((s) => s.trim()).filter(Boolean)
  return k === 'retention_days' ? Number(form[k]) : form[k]
}
const days = computed(() => Number(form.retention_days))
const validDays = computed(() => Number.isInteger(days.value) && days.value >= 1 && days.value <= 3650)
const dirty = computed(() => !created.value && keys.some((k) => form[k] !== original.value[k]))
const complete = computed(() => !!(form.name.trim() && form.domain.trim() && form.timezone) && validDays.value)

function fill(site: SiteDetail) {
  saved.value = site
  for (const k of keys) (form[k] as string | boolean) = k === 'excluded_ips' ? site[k].join('\n') : k === 'retention_days' ? String(site[k]) : site[k]
  original.value = { ...form }
}

const site = useLoad(() => api.site(props.siteId!))
async function load() {
  await site.load()
  if (site.data.value) fill(site.data.value)
}
if (props.siteId) void load()

const detailDays = ref<number>()
// 안내 문구에만 쓰므로 실패해도 화면은 그대로 둔다.
if (props.siteId) void api.info(props.siteId).then((i) => (detailDays.value = i.detail_retention_days), () => {})
const retentionHint = computed(() =>
  '시간·일 단위 통계를 이 기간 동안 보관합니다' +
  (detailDays.value ? `. 시간 단위 추이와 페이지별 항목 순위는 최근 ${detailDays.value}일만 남습니다` : ''))
const notFound = computed(() => site.error.value instanceof ApiError && site.error.value.code === 'SITE_NOT_FOUND')

const shrinking = ref(false) // 보관 기간 축소를 확인하는 중
async function save(confirmed = false) {
  if (busy.value || !complete.value) return
  if (!confirmed && props.siteId && days.value < Number(original.value.retention_days)) {
    shrinking.value = true
    return
  }
  shrinking.value = false
  busy.value = true
  failed.value = ''
  done.value = false
  try {
    if (props.siteId) {
      const changed: SiteInput = Object.fromEntries(keys.filter((k) => form[k] !== original.value[k]).map((k) => [k, value(k)]))
      fill(await api.updateSite(props.siteId, changed))
      done.value = true
    } else {
      saved.value = await api.createSite({ name: form.name, domain: form.domain, timezone: form.timezone, retention_days: days.value })
      created.value = true
    }
  } catch (e) {
    failed.value = errorText(e) // 입력한 값은 유지한다
  } finally {
    busy.value = false
  }
}

// 삭제는 사이트 이름을 입력해야 실행된다.
const deleting = ref(false)
const typed = ref('')
const deleteFailed = ref('')
function askDelete() {
  typed.value = ''
  deleteFailed.value = ''
  deleting.value = true
}
async function remove() {
  if (busy.value || typed.value !== original.value.name) return
  busy.value = true
  deleteFailed.value = ''
  try {
    await api.deleteSite(props.siteId!)
    original.value = { ...form } // 저장하지 않은 변경이 있어도 묻지 않고 떠난다
    await router.push('/')
  } catch (e) {
    deleteFailed.value = errorText(e)
  } finally {
    busy.value = false
  }
}

// 저장하지 않고 떠나면 확인을 묻는다.
const asking = ref(false)
let answer: (leave: boolean) => void = () => {}
function reply(leave: boolean) {
  asking.value = false
  answer(leave)
}
onBeforeRouteLeave((to) => {
  if (!dirty.value || to.path === '/login') return true
  answer(false)
  asking.value = true
  return new Promise<boolean>((resolve) => (answer = resolve))
})
const warn = (e: BeforeUnloadEvent) => {
  if (dirty.value) e.preventDefault()
}
window.addEventListener('beforeunload', warn)
onBeforeUnmount(() => window.removeEventListener('beforeunload', warn))
</script>

<template>
  <NotFoundView v-if="notFound" />
  <StateBlock v-else-if="siteId && !saved" :loading="site.loading.value" :slow="site.slow.value" :error="site.error.value" @retry="load" />

  <div v-else-if="created && saved" class="mx-auto" style="max-width: 760px">
    <v-card>
      <v-card-item title="사이트를 등록했습니다" subtitle="블로그의 모든 페이지에 아래 코드를 넣으세요." />
      <v-card-text><InstallCode :snippet="saved.install_snippet" /></v-card-text>
      <v-card-actions>
        <v-spacer />
        <v-btn color="primary" variant="flat" @click="router.push(`/sites/${saved.site_id}`)">통계 보기</v-btn>
      </v-card-actions>
    </v-card>
  </div>

  <v-form v-else class="mx-auto" style="max-width: 760px" @submit.prevent="save()">
    <v-btn variant="text" :prepend-icon="mdiChevronLeft" :to="siteId ? `/sites/${siteId}` : '/'" class="mb-2">
      {{ siteId ? original.name : '사이트' }}
    </v-btn>
    <div class="d-flex flex-wrap align-center ga-2 mb-4">
      <h1 class="text-headline-medium font-weight-bold">{{ siteId ? '사이트 설정' : '사이트 추가' }}</h1>
      <v-spacer />
      <span v-if="siteId && dirty" class="text-body-medium text-warning">저장하지 않은 변경이 있습니다</span>
      <span v-else-if="done" class="text-body-medium text-success" role="status">저장했습니다</span>
      <v-btn type="submit" color="primary" :loading="busy" :disabled="!complete || (!!siteId && !dirty)">저장</v-btn>
    </div>
    <v-alert v-if="failed" type="error" variant="tonal" class="mb-3">{{ failed }}</v-alert>

    <v-card class="mb-3">
      <v-card-item><v-card-title class="text-title-medium">기본</v-card-title></v-card-item>
      <v-card-text class="d-flex flex-column ga-2">
        <v-text-field v-model="form.name" label="이름" maxlength="100" variant="outlined" />
        <v-text-field v-model="form.domain" label="도메인" placeholder="blog.example.com" hint="https:// 와 경로를 빼고 입력합니다" persistent-hint variant="outlined" />
        <v-autocomplete v-model="form.timezone" :items="timezones" label="시간대" variant="outlined" />
        <v-text-field v-model="form.retention_days" type="number" min="1" max="3650" label="보관 기간(일)" variant="outlined" :error-messages="validDays ? [] : ['1~3650 의 정수를 입력하세요']" :hint="retentionHint" persistent-hint />
      </v-card-text>
    </v-card>

    <template v-if="siteId && saved">
      <v-card class="mb-3">
        <v-card-item><v-card-title class="text-title-medium">공개</v-card-title></v-card-item>
        <v-card-text>
          <v-switch v-model="form.counter_enabled" label="카운터 API 공개" color="primary" hint="로그인 없이 방문 수를 조회할 수 있습니다" persistent-hint />
        </v-card-text>
      </v-card>
      <v-card class="mb-3">
        <v-card-item><v-card-title class="text-title-medium">수집 제외</v-card-title></v-card-item>
        <v-card-text>
          <v-switch v-model="form.restrict_domain" label="허용 도메인 제한" color="primary" hint="도메인이 다른 곳에서 온 수집은 버립니다" persistent-hint />
          <v-switch v-model="form.exclude_localhost" label="localhost 제외" color="primary" hint="개발 중의 방문을 세지 않습니다" persistent-hint />
          <v-textarea v-model="form.excluded_ips" label="제외 IP 대역" rows="3" variant="outlined" class="mt-4" hint="한 줄에 하나씩 CIDR 로 입력합니다 (예: 203.0.113.0/24)" persistent-hint />
          <v-alert type="info" variant="tonal" class="mt-4">
            자신의 브라우저 제외 : 그 브라우저에서
            <code style="word-break: break-all">https://{{ original.domain }}/#licnt-ignore</code>
            를 한 번 엽니다. 다시 열면 해제됩니다.
          </v-alert>
        </v-card-text>
      </v-card>
      <v-card class="mb-3">
        <v-card-item><v-card-title class="text-title-medium">통계 API</v-card-title></v-card-item>
        <v-card-text>
          <p class="mb-2">
            사이트 ID : API 주소 <code style="word-break: break-all">/v1/sites/{사이트 ID}/summary</code> 에 씁니다.
            토큰은 <RouterLink to="/tokens" class="text-primary">API 토큰</RouterLink>에서 발급합니다.
          </p>
          <InstallCode :snippet="saved.site_id" label="ID 복사" />
        </v-card-text>
      </v-card>
      <v-card class="mb-3">
        <v-card-item><v-card-title class="text-title-medium">설치 코드</v-card-title></v-card-item>
        <v-card-text><InstallCode :snippet="saved.install_snippet" /></v-card-text>
      </v-card>
      <v-card>
        <v-card-item><v-card-title class="text-title-medium text-error">위험</v-card-title></v-card-item>
        <v-card-text>
          <p class="mb-3">사이트를 삭제하면 통계와 API 토큰이 함께 지워지며 되돌릴 수 없습니다.</p>
          <v-btn color="error" variant="outlined" @click="askDelete">사이트 삭제</v-btn>
        </v-card-text>
      </v-card>
    </template>
  </v-form>

  <v-dialog v-model="shrinking" max-width="420">
    <v-card title="보관 기간을 줄일까요?">
      <v-card-text>{{ original.retention_days }}일 → {{ days }}일. {{ days }}일보다 오래된 시간·일 단위 통계가 지워집니다. 누적 카운터는 유지됩니다. 이미 만든 월별 보관 파일은 바뀌지 않습니다.</v-card-text>
      <v-card-actions>
        <v-spacer />
        <v-btn @click="shrinking = false">취소</v-btn>
        <v-btn color="error" variant="flat" @click="save(true)">줄이고 저장</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>

  <v-dialog v-model="deleting" max-width="420">
    <v-card title="사이트를 삭제할까요?">
      <v-card-text>
        <p class="mb-4">"{{ original.name }}"의 시간·일 통계, 항목 통계, 누적 카운터, API 토큰이 지워집니다. 되돌릴 수 없습니다. 이미 만든 월별 보관 파일에 담긴 지난 통계는 지워지지 않습니다.</p>
        <v-alert v-if="deleteFailed" type="error" variant="tonal" class="mb-3">{{ deleteFailed }}</v-alert>
        <v-text-field v-model="typed" label="확인을 위해 사이트 이름을 입력하세요" variant="outlined" hide-details autocomplete="off" @keydown.enter.prevent="remove" />
      </v-card-text>
      <v-card-actions>
        <v-spacer />
        <v-btn @click="deleting = false">취소</v-btn>
        <v-btn color="error" variant="flat" :loading="busy" :disabled="typed !== original.name" @click="remove">삭제</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>

  <v-dialog :model-value="asking" max-width="420" @update:model-value="reply(false)">
    <v-card title="저장하지 않고 나갈까요?" text="변경한 내용이 사라집니다.">
      <v-card-actions>
        <v-spacer />
        <v-btn @click="reply(false)">계속 편집</v-btn>
        <v-btn color="primary" variant="flat" @click="reply(true)">나가기</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>
