<!-- 페이지뷰와 방문의 나란한 세로 막대. 하나의 축을 쓴다. -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import type { Summary } from '../api'
import { num, ticks, timeLabel } from '../lib/format'
import { SERIES } from '../plugins/vuetify'

const props = defineProps<{ summary: Summary; note?: string }>()

const H = 280
const LEFT = 56
const BOTTOM = 24
const TOP = 8

const box = ref<HTMLElement>()
const width = ref(800)
const active = ref<number>()
const asTable = ref(false)
let observer: ResizeObserver | undefined

onMounted(() => {
  observer = new ResizeObserver(([e]) => {
    if (e.contentRect.width) width.value = e.contentRect.width
  })
  observer.observe(box.value!)
})
onBeforeUnmount(() => observer?.disconnect())

const points = computed(() => props.summary.series.map((p) => ({ ...p, ...timeLabel(p.time, props.summary.unit) })))
const scale = computed(() => ticks(Math.max(0, ...points.value.map((p) => Math.max(p.views, p.visits)))))
const slot = computed(() => (width.value - LEFT) / Math.max(points.value.length, 1))
const barWidth = computed(() => Math.max(1, Math.min(24, (slot.value - 4) / 2 - 1)))
const labelEvery = computed(() => Math.max(1, Math.ceil(44 / slot.value)))
const y = (v: number) => TOP + (H - TOP - BOTTOM) * (1 - v / scale.value[scale.value.length - 1])
const x = (i: number) => LEFT + slot.value * i + slot.value / 2

/** 위쪽만 둥근 막대 */
function bar(left: number, value: number): string {
  const w = barWidth.value
  const top = y(value)
  const base = y(0)
  const r = Math.min(4, w / 2, base - top)
  return `M${left},${base}V${top + r}q0,-${r} ${r},-${r}h${w - 2 * r}q${r},0 ${r},${r}V${base}Z`
}

const tip = computed(() => (active.value === undefined ? undefined : points.value[active.value]))
const tipLeft = computed(() => Math.min(Math.max((active.value === undefined ? 0 : x(active.value)) + 12, 0), width.value - 170))
</script>

<template>
  <v-card class="mb-3">
    <v-card-item>
      <v-card-title class="text-title-medium">
        추이 <span class="text-body-small text-medium-emphasis ml-1">{{ summary.unit === 'hour' ? '시간' : '일' }} 단위</span>
      </v-card-title>
      <v-card-subtitle v-if="note" class="text-wrap">{{ note }}</v-card-subtitle>
      <template #append>
        <span class="d-inline-flex align-center ga-3 text-body-small mr-3">
          <span><span class="dot" :style="{ background: SERIES.views }" />페이지뷰</span>
          <span><span class="dot" :style="{ background: SERIES.visits }" />방문</span>
        </span>
        <v-btn variant="outlined" size="small" @click="asTable = !asTable">{{ asTable ? '그래프로 보기' : '표로 보기' }}</v-btn>
      </template>
    </v-card-item>
    <v-card-text>
      <div v-show="!asTable" ref="box" class="chart" @mouseleave="active = undefined">
        <svg :width="width" :height="H" role="group" aria-label="페이지뷰와 방문의 추이">
          <g v-for="t in scale" :key="t">
            <line :x1="LEFT" :x2="width" :y1="y(t)" :y2="y(t)" class="grid" />
            <text :x="LEFT - 8" :y="y(t) + 4" text-anchor="end" class="label">{{ num(t) }}</text>
          </g>
          <g
            v-for="(p, i) in points"
            :key="p.time"
            tabindex="0"
            role="img"
            :aria-label="`${p.full} 페이지뷰 ${num(p.views)}, 방문 ${num(p.visits)}`"
            @mouseenter="active = i"
            @click="active = i"
            @focus="active = i"
            @blur="active = undefined"
          >
            <rect :x="LEFT + slot * i" :y="TOP" :width="slot" :height="H - TOP - BOTTOM" :class="active === i ? 'hover' : 'hit'" />
            <path :d="bar(x(i) - barWidth - 1, p.views)" :fill="SERIES.views" />
            <path :d="bar(x(i) + 1, p.visits)" :fill="SERIES.visits" />
            <text v-if="i % labelEvery === 0" :x="x(i)" :y="H - 6" text-anchor="middle" class="label">{{ p.axis }}</text>
          </g>
        </svg>
        <v-sheet v-if="tip" class="tip pa-2 text-body-small" :style="{ left: `${tipLeft}px` }" elevation="4" rounded>
          <div>{{ tip.full }}</div>
          <div class="d-flex justify-space-between"><span>페이지뷰</span><b>{{ num(tip.views) }}</b></div>
          <div class="d-flex justify-space-between"><span>방문</span><b>{{ num(tip.visits) }}</b></div>
        </v-sheet>
      </div>
      <v-table v-if="asTable" density="compact" height="280" fixed-header>
        <thead>
          <tr><th>시각</th><th class="text-right">페이지뷰</th><th class="text-right">방문</th></tr>
        </thead>
        <tbody>
          <tr v-for="p in points" :key="p.time">
            <td>{{ p.full }}</td><td class="text-right">{{ num(p.views) }}</td><td class="text-right">{{ num(p.visits) }}</td>
          </tr>
        </tbody>
      </v-table>
    </v-card-text>
  </v-card>
</template>

<style scoped>
.chart { position: relative; height: 280px; overflow: hidden; }
.grid { stroke: rgba(var(--v-border-color), var(--v-border-opacity)); }
.label { font-size: 11px; fill: rgba(var(--v-theme-on-surface), var(--v-medium-emphasis-opacity)); }
.hit { fill: transparent; }
.hover { fill: rgba(var(--v-theme-on-surface), 0.06); }
.tip { position: absolute; top: 8px; width: 160px; pointer-events: none; }
.dot { display: inline-block; width: 10px; height: 10px; border-radius: 3px; margin-right: 5px; }
</style>
