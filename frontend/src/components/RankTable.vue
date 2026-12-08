<!-- 항목 순위. 수집한 값은 글자로만 표시한다. -->
<script setup lang="ts">
import { mdiOpenInNew } from '@mdi/js'
import { computed, watch } from 'vue'
import { api, type Range } from '../api'
import { externalLink, middle, num, valueLabel } from '../lib/format'
import { useLoad } from '../lib/load'
import StateBlock from './StateBlock.vue'

const props = defineProps<{ siteId: string; kind: string; title: string; range: Range }>()
const rank = useLoad(() => api.dimension(props.siteId, props.kind, props.range))
watch(() => props.range, () => void rank.load(), { immediate: true })
const max = computed(() => Math.max(1, ...(rank.data.value?.items.map((i) => i.views) ?? [])))
</script>

<template>
  <StateBlock v-if="rank.loading.value || rank.error.value" class="h-100" :loading="rank.loading.value" :error="rank.error.value" :title="title" @retry="rank.load" />
  <v-card v-else class="h-100">
    <v-card-item><v-card-title class="text-title-medium">{{ title }}</v-card-title></v-card-item>
    <v-table density="compact">
      <thead>
        <tr><th>값</th><th class="text-right">페이지뷰</th><th class="text-right">방문</th></tr>
      </thead>
      <tbody>
        <tr v-for="i in rank.data.value?.items" :key="i.value">
          <td class="value">
            <div class="bar bg-primary" :style="{ width: `${(i.views / max) * 100}%` }" />
            <span class="text" :title="i.value">{{ middle(valueLabel(kind, i.value), 28) }}</span>
            <a
              v-if="kind === 'referrer' && externalLink(i.value)"
              :href="externalLink(i.value)"
              target="_blank"
              rel="noopener noreferrer"
              referrerpolicy="no-referrer"
              class="open text-medium-emphasis ml-1"
              :aria-label="`${i.value} 열기`"
            ><v-icon :icon="mdiOpenInNew" size="14" /></a>
          </td>
          <td class="text-right">{{ num(i.views) }}</td>
          <td class="text-right text-medium-emphasis">{{ num(i.visits) }}</td>
        </tr>
      </tbody>
    </v-table>
    <v-card-text v-if="!rank.data.value?.items.length" class="text-medium-emphasis">기록이 없습니다</v-card-text>
  </v-card>
</template>

<style scoped>
.value { position: relative; word-break: break-all; }
.bar { position: absolute; left: 8px; top: 6px; bottom: 6px; max-width: calc(100% - 16px); opacity: 0.14; border-radius: 4px; }
.text, .open { position: relative; }
</style>
