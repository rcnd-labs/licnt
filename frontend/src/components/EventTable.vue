<!-- 이벤트 이름과 횟수. 페이지뷰 합계에 포함하지 않는다. -->
<script setup lang="ts">
import { watch } from 'vue'
import { api, type Range } from '../api'
import { middle, num } from '../lib/format'
import { useLoad } from '../lib/load'
import StateBlock from './StateBlock.vue'

const LIMIT = 100 // API 의 상한

const props = defineProps<{ siteId: string; range: Range }>()
const events = useLoad(() => api.events(props.siteId, props.range, LIMIT))
watch(() => props.range, () => void events.load(), { immediate: true })
</script>

<template>
  <StateBlock v-if="events.loading.value || events.error.value" :loading="events.loading.value" :error="events.error.value" title="이벤트" @retry="events.load" />
  <v-card v-else>
    <v-card-item>
      <v-card-title class="text-title-medium">
        이벤트 <span class="text-body-small text-medium-emphasis ml-1">페이지뷰 합계에 포함하지 않는다</span>
      </v-card-title>
    </v-card-item>
    <v-table v-if="events.data.value?.items.length" density="compact">
      <thead>
        <tr><th>이름</th><th class="text-right">횟수</th></tr>
      </thead>
      <tbody>
        <tr v-for="e in events.data.value.items" :key="e.path">
          <td style="word-break: break-all" :title="e.path">{{ middle(e.path) }}</td>
          <td class="text-right">{{ num(e.views) }}</td>
        </tr>
      </tbody>
    </v-table>
    <v-card-text v-else class="text-medium-emphasis">
      기록이 없습니다. 요소에 <code>data-licnt-event="이름"</code> 을 두면 누를 때 셉니다.
    </v-card-text>
  </v-card>
</template>
