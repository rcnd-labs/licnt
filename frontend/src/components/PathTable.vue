<!-- 페이지 순위. 10개씩 늘린다. 경로를 누르면 화면 전체가 그 경로로 좁혀진다. -->
<script setup lang="ts">
import { ref, shallowRef, watch } from 'vue'
import { api, type PathRank, type Range } from '../api'
import { errorText } from '../api/client'
import { middle, num } from '../lib/format'
import { useLoad } from '../lib/load'
import StateBlock from './StateBlock.vue'

const props = defineProps<{ siteId: string; range: Range }>()
defineEmits<{ pick: [path: string] }>()

const first = useLoad(() => api.paths(props.siteId, props.range, 0))
const items = shallowRef<PathRank['items']>([])
const hasMore = ref(false)
const busy = ref(false)
const moreError = ref('')
let generation = 0

watch(
  () => props.range,
  () => {
    generation++
    busy.value = false
    moreError.value = ''
    void first.load()
  },
  { immediate: true },
)
watch(first.data, (d) => {
  items.value = d?.items ?? []
  hasMore.value = d?.has_more ?? false
})

async function more() {
  const mine = generation
  busy.value = true
  moreError.value = ''
  try {
    const next = await api.paths(props.siteId, props.range, items.value.length)
    if (mine !== generation) return
    items.value = [...items.value, ...next.items]
    hasMore.value = next.has_more
  } catch (e) {
    if (mine === generation) moreError.value = errorText(e)
  } finally {
    if (mine === generation) busy.value = false
  }
}
</script>

<template>
  <StateBlock v-if="first.loading.value || first.error.value" class="mb-3" :loading="first.loading.value" :error="first.error.value" title="페이지" @retry="first.load" />
  <v-card v-else class="mb-3">
    <v-card-item>
      <v-card-title class="text-title-medium">
        페이지 <span class="text-body-small text-medium-emphasis ml-1">경로를 누르면 그 경로만 본다</span>
      </v-card-title>
    </v-card-item>
    <v-table density="comfortable">
      <thead>
        <tr><th>경로</th><th class="text-right">페이지뷰</th><th class="text-right">방문</th></tr>
      </thead>
      <tbody>
        <tr v-for="p in items" :key="p.path">
          <td style="word-break: break-all">
            <button type="button" class="link text-primary" :title="p.path" @click="$emit('pick', p.path)">{{ middle(p.path) }}</button>
          </td>
          <td class="text-right">{{ num(p.views) }}</td>
          <td class="text-right">{{ num(p.visits) }}</td>
        </tr>
      </tbody>
    </v-table>
    <div v-if="hasMore" class="text-center pa-3">
      <v-btn variant="outlined" :loading="busy" @click="more">더 보기</v-btn>
      <div v-if="moreError" class="text-error text-body-small mt-2" role="alert">{{ moreError }}</div>
    </div>
  </v-card>
</template>

<style scoped>
.link { border: 0; background: none; padding: 0; font: inherit; text-align: left; text-decoration: underline; cursor: pointer; }
</style>
