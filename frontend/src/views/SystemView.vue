<!-- 시스템 상태(S06). 값은 지금 응답한 인스턴스의 것이다. -->
<script setup lang="ts">
import { mdiRefresh } from '@mdi/js'
import { computed, ref } from 'vue'
import { api } from '../api'
import StateBlock from '../components/StateBlock.vue'
import { ago, megabytes, num } from '../lib/format'
import { useLoad } from '../lib/load'

const now = ref(new Date())
const storage = useLoad(async () => {
  const s = await api.storage()
  now.value = new Date()
  return s
})
void storage.load()

const s = computed(() => storage.data.value)
const percent = computed(() => (s.value ? Math.round((s.value.db_size_bytes / s.value.max_size_bytes) * 100) : 0))
const over = computed(() => !!s.value && s.value.db_size_bytes > s.value.max_size_bytes)
// 복제한 적이 없는 새 인스턴스는 실패가 아니다.
const failedReplication = computed(() => !!s.value && !s.value.replication_ok && (!!s.value.last_replication_at || !!s.value.last_flush_at))

const clock = (iso: string) => new Date(iso).toLocaleTimeString('en-GB')
const day = (iso: string) => new Date(iso).toLocaleDateString('sv-SE')
const since = (iso: string) => ago(new Date(iso), now.value)

const cards = computed(() => {
  const v = s.value
  if (!v) return []
  const flush = v.last_flush_at
  const repl = v.last_replication_at
  return [
    { title: 'DB 크기', value: megabytes(v.db_size_bytes), note: `한도 ${megabytes(v.max_size_bytes)} 의 ${percent.value}%`, bar: true },
    { title: '작성 권한', value: v.writer ? '이 인스턴스' : '없음', note: '쓰는 동안만 가집니다' },
    { title: '마지막 플러시', value: flush ? clock(flush) : '없음', note: flush ? `${day(flush)} · ${since(flush)}` : '이 인스턴스를 시작한 뒤' },
    {
      title: '마지막 복제',
      value: failedReplication.value ? '실패' : repl ? '정상' : '없음',
      note: repl ? `${failedReplication.value ? '마지막 성공 ' : ''}${clock(repl)} · ${since(repl)}` : '이 인스턴스를 시작한 뒤',
    },
    { title: '반영 대기 히트', value: num(v.buffered_hits), note: '아직 DB 에 반영하지 않음' },
    { title: '버린 히트', value: num(v.dropped_hits), note: '인스턴스를 시작한 뒤' },
  ]
})
</script>

<template>
  <div class="d-flex flex-wrap align-center ga-2 mb-4">
    <h1 class="text-headline-medium font-weight-bold">시스템 상태</h1>
    <v-spacer />
    <v-btn variant="outlined" :prepend-icon="mdiRefresh" @click="storage.load">새로 고침</v-btn>
  </div>

  <StateBlock v-if="storage.loading.value || storage.error.value" :loading="storage.loading.value" :slow="storage.slow.value" :error="storage.error.value" @retry="storage.load" />
  <template v-else-if="s">
    <v-alert v-if="over" type="warning" variant="tonal" class="mb-3">DB 크기가 한도를 넘었습니다. 보관 기간을 줄이세요.</v-alert>
    <v-alert v-if="failedReplication" type="error" variant="tonal" class="mb-3">
      복제에 실패한 상태입니다. 마지막 성공 이후의 데이터는 아직 보존되지 않았습니다.
    </v-alert>
    <v-row dense>
      <v-col v-for="c in cards" :key="c.title" cols="12" sm="6" md="4">
        <v-card height="100%">
          <v-card-text>
            <div class="text-body-medium text-medium-emphasis">{{ c.title }}</div>
            <div class="text-headline-medium font-weight-bold">{{ c.value }}</div>
            <div class="text-body-small text-medium-emphasis">{{ c.note }}</div>
            <v-progress-linear v-if="c.bar" :model-value="percent" :color="over ? 'warning' : 'primary'" height="8" rounded class="mt-3" aria-label="DB 크기 비율" />
          </v-card-text>
        </v-card>
      </v-col>
    </v-row>
  </template>
</template>
