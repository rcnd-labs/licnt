<script setup lang="ts">
import { useDisplay } from 'vuetify'
import { mdiChartBar, mdiCog, mdiDotsHorizontal, mdiDownload, mdiMenuDown, mdiRefresh } from '@mdi/js'
import { computed, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, type Range } from '../api'
import { ApiError, errorText } from '../api/client'
import EventTable from '../components/EventTable.vue'
import InstallCode from '../components/InstallCode.vue'
import PathTable from '../components/PathTable.vue'
import PeriodPicker from '../components/PeriodPicker.vue'
import RankTable from '../components/RankTable.vue'
import StateBlock from '../components/StateBlock.vue'
import TrendChart from '../components/TrendChart.vue'
import { DIMENSIONS, num } from '../lib/format'
import { useLoad } from '../lib/load'
import { fromQuery, todayIn, toQuery, type Selection } from '../lib/period'
import { SERIES } from '../plugins/vuetify'
import NotFoundView from './NotFoundView.vue'

const { xs } = useDisplay()
const props = defineProps<{ siteId: string }>()
const route = useRoute()
const router = useRouter()

const info = useLoad(() => api.info(props.siteId))
const others = useLoad(async () => (await api.sites()).items)
const snippet = useLoad(async () => (await api.site(props.siteId)).install_snippet)

const selection = shallowRef<Selection>()
const range = shallowRef<Range>() // 바뀌면 아래 영역이 다시 조회한다
const summary = useLoad(() => api.summary(props.siteId, range.value!))

// 주소의 쿼리가 조회 조건이다. 새로 고침도 여기를 지난다.
function apply() {
  const site = info.data.value
  if (!site?.has_data) return
  const s = fromQuery(route.query, todayIn(site.timezone))
  selection.value = s
  range.value = { from: s.from, to: s.to, path: s.path }
  void summary.load()
}
watch(() => route.query, apply)

async function refresh() {
  await info.load()
  if (info.data.value && !info.data.value.has_data) void snippet.load()
  apply()
}
void refresh()
void others.load()

const exporting = ref(false)
const exportFailed = ref('')
async function exportCsv() {
  exporting.value = true
  try {
    await api.exportCsv(props.siteId, range.value!)
  } catch (e) {
    exportFailed.value = errorText(e)
  } finally {
    exporting.value = false
  }
}

const change = (next: Selection) => router.push({ query: toQuery(next) })
const pickPath = (path: string) => change({ ...selection.value!, path })
const notFound = computed(() => info.error.value instanceof ApiError && info.error.value.code === 'SITE_NOT_FOUND')
const empty = computed(() => summary.data.value?.total.views === 0)

// 상세 보관 기간 앞의 날짜가 들어간 기간은 없는 정보를 알린다.
const detailFrom = computed(() => summary.data.value?.detail_from)
const shortRange = computed(() => !!range.value && Date.parse(range.value.to) - Date.parse(range.value.from) <= 86_400_000)
const trendNote = computed(() => (detailFrom.value && shortRange.value ? `${detailFrom.value} 이전은 일 단위로만 남아 있습니다` : ''))
const pathNote = computed(() => (selection.value?.path && detailFrom.value ? `페이지별 항목 순위는 ${detailFrom.value}부터의 기록입니다` : ''))
const noPathRanks = computed(() => !!pathNote.value && range.value!.to < detailFrom.value!)
</script>

<template>
  <NotFoundView v-if="notFound" />
  <StateBlock v-else-if="!info.data.value" :loading="info.loading.value" :slow="info.slow.value" :error="info.error.value" @retry="refresh" />
  <template v-else>
    <div class="d-flex flex-wrap align-center ga-2 mb-4">
      <h1 class="text-headline-medium font-weight-bold">{{ info.data.value.name }}</h1>
      <v-menu v-if="(others.data.value?.length ?? 0) > 1">
        <template #activator="{ props: activator }">
          <v-btn v-bind="activator" :icon="mdiMenuDown" variant="text" aria-label="다른 사이트" />
        </template>
        <v-list>
          <!-- 선택한 기간은 유지하고 경로 필터는 뺀다 -->
          <v-list-item
            v-for="s in others.data.value"
            :key="s.site_id"
            :title="s.name"
            :subtitle="s.domain"
            :to="{ path: `/sites/${s.site_id}`, query: selection ? toQuery({ ...selection, path: '' }) : {} }"
          />
        </v-list>
      </v-menu>
      <span v-if="!xs" class="text-medium-emphasis">{{ info.data.value.domain }}</span>
      <v-spacer />
      <v-menu v-if="xs">
        <template #activator="{ props: activator }">
          <v-btn v-bind="activator" :icon="mdiDotsHorizontal" variant="text" aria-label="더 보기" />
        </template>
        <v-list min-width="180">
          <v-list-item :prepend-icon="mdiRefresh" title="새로 고침" @click="refresh" />
          <v-list-item :prepend-icon="mdiDownload" title="CSV" :disabled="!range || exporting" @click="exportCsv" />
          <v-list-item :prepend-icon="mdiCog" title="설정" :to="`/sites/${siteId}/settings`" />
        </v-list>
      </v-menu>
      <template v-else>
        <v-btn variant="outlined" :prepend-icon="mdiRefresh" @click="refresh">새로 고침</v-btn>
        <v-btn variant="outlined" :prepend-icon="mdiDownload" :loading="exporting" :disabled="!range" @click="exportCsv">CSV</v-btn>
        <v-btn variant="outlined" :prepend-icon="mdiCog" :to="`/sites/${siteId}/settings`">설정</v-btn>
      </template>
    </div>

    <v-snackbar :model-value="!!exportFailed" @update:model-value="exportFailed = ''">{{ exportFailed }}</v-snackbar>

    <template v-if="!info.data.value.has_data">
      <StateBlock v-if="!snippet.data.value" :loading="snippet.loading.value" :error="snippet.error.value" @retry="snippet.load" />
      <v-card v-else>
        <v-card-item title="아직 수집한 기록이 없습니다" subtitle="블로그의 모든 페이지에 아래 코드를 넣으세요." />
        <v-card-text>
          <InstallCode :snippet="snippet.data.value" />
          <p class="mt-4">블로그 페이지를 한 번 연 뒤 이 화면에서 "새로 고침"을 누릅니다. 자신의 브라우저를 제외했다면 다른 브라우저로 여세요.</p>
        </v-card-text>
      </v-card>
    </template>

    <template v-else-if="selection && range">
      <PeriodPicker :selection="selection" :timezone="info.data.value.timezone" @change="change" />
      <v-chip v-if="selection.path" closable color="primary" class="mb-3" @click:close="pickPath('')">경로: {{ selection.path }}</v-chip>

      <StateBlock v-if="summary.loading.value || summary.error.value" class="mb-3" :loading="summary.loading.value" :slow="summary.slow.value" :error="summary.error.value" @retry="summary.load" />
      <template v-else-if="summary.data.value">
        <v-row dense class="mb-1">
          <v-col v-for="c in [{ key: 'views', label: '페이지뷰' }, { key: 'visits', label: '방문' }] as const" :key="c.key" cols="6">
            <v-card>
              <v-card-text>
                <div class="text-body-medium text-medium-emphasis">
                  <span class="dot" :style="{ background: SERIES[c.key] }" />{{ c.label }}
                </div>
                <div class="text-headline-large font-weight-bold">{{ num(summary.data.value.total[c.key]) }}</div>
              </v-card-text>
            </v-card>
          </v-col>
        </v-row>
        <StateBlock v-if="empty" title="이 기간의 기록이 없습니다" :icon="mdiChartBar" />
        <TrendChart v-else :summary="summary.data.value" :note="trendNote" />
      </template>

      <template v-if="!empty">
        <PathTable v-if="!selection.path" :site-id="siteId" :range="range" @pick="pickPath" />
        <v-alert v-if="pathNote" type="info" variant="tonal" density="compact" class="mb-3">{{ pathNote }}</v-alert>
        <v-row v-if="!noPathRanks" dense>
          <v-col v-for="d in DIMENSIONS" :key="d.kind" cols="12" sm="6" md="4">
            <RankTable :site-id="siteId" :kind="d.kind" :title="d.title" :range="range" />
          </v-col>
        </v-row>
        <!-- 이벤트는 페이지와 연결해 저장하지 않으므로 경로 필터 중에는 보이지 않는다 -->
        <EventTable v-if="!selection.path" class="mt-3" :site-id="siteId" :range="range" />
      </template>
    </template>
  </template>
</template>

<style scoped>
.dot { display: inline-block; width: 10px; height: 10px; border-radius: 3px; margin-right: 6px; }
</style>
