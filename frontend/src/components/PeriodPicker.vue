<script setup lang="ts">
import { ref, watch } from 'vue'
import { useDisplay } from 'vuetify'
import { PERIODS, type PeriodKey, type Selection } from '../lib/period'

const props = defineProps<{ selection: Selection; timezone: string }>()
const emit = defineEmits<{ change: [next: Selection] }>()

const { xs } = useDisplay() // 휴대 폭에서는 여섯 버튼이 한 줄에 들어가게 줄인다
const custom = ref(false)
const from = ref('')
const to = ref('')
watch(
  () => props.selection,
  (s) => {
    custom.value = s.period === 'custom'
    from.value = s.from
    to.value = s.to
  },
  { immediate: true },
)

function pick(period: PeriodKey) {
  custom.value = period === 'custom'
  if (period !== 'custom') emit('change', { ...props.selection, period })
}
const apply = () => emit('change', { ...props.selection, period: 'custom', from: from.value, to: to.value })
</script>

<template>
  <div class="d-flex flex-wrap align-center ga-3 mb-3">
    <div style="max-width: 100%; overflow-x: auto">
      <v-btn-toggle :model-value="custom ? 'custom' : selection.period" color="primary" variant="outlined" divided mandatory :density="xs ? 'compact' : 'default'">
        <v-btn v-for="p in PERIODS" :key="p.key" :value="p.key" @click="pick(p.key)" :size="xs ? 'small' : 'default'" :style="xs ? 'min-width: 0; padding: 0 10px' : undefined">
          {{ xs && p.key === 'custom' ? '직접' : p.label }}
        </v-btn>
      </v-btn-toggle>
    </div>
    <v-spacer />
    <span class="text-body-medium text-medium-emphasis">
      {{ selection.from === selection.to ? selection.from : `${selection.from} ~ ${selection.to}` }} · {{ timezone }}
    </span>
  </div>
  <v-form v-if="custom" class="d-flex flex-wrap ga-3 mb-3" @submit.prevent="apply">
    <v-text-field v-model="from" type="date" label="시작일" variant="outlined" density="compact" hide-details style="max-width: 200px" />
    <v-text-field v-model="to" type="date" label="종료일" variant="outlined" density="compact" hide-details style="max-width: 200px" />
    <v-btn type="submit" color="primary" :disabled="!from || !to || from > to">적용</v-btn>
  </v-form>
</template>
