<script setup lang="ts">
import { mdiPlus, mdiRefresh, mdiWeb } from '@mdi/js'
import { useRouter } from 'vue-router'
import { useDisplay } from 'vuetify'
import { api } from '../api'
import StateBlock from '../components/StateBlock.vue'
import { num } from '../lib/format'
import { useLoad } from '../lib/load'

const router = useRouter()
const { smAndDown } = useDisplay()
const sites = useLoad(async () => (await api.sites()).items)
void sites.load()
const open = (id: string) => router.push(`/sites/${id}`)
</script>

<template>
  <div class="d-flex flex-wrap align-center ga-2 mb-4">
    <h1 class="text-headline-medium font-weight-bold">사이트</h1>
    <v-spacer />
    <v-btn variant="outlined" :prepend-icon="mdiRefresh" @click="sites.load">새로 고침</v-btn>
    <v-btn color="primary" :prepend-icon="mdiPlus" to="/sites/new">사이트 추가</v-btn>
  </div>

  <StateBlock v-if="sites.loading.value || sites.error.value" :loading="sites.loading.value" :slow="sites.slow.value" :error="sites.error.value" @retry="sites.load" />
  <StateBlock v-else-if="!sites.data.value?.length" title="등록한 사이트가 없습니다" text="사이트를 추가하면 설치 코드를 받을 수 있습니다." :icon="mdiWeb">
    <v-btn to="/sites/new" color="primary" variant="tonal" class="mt-4">사이트 추가</v-btn>
  </StateBlock>

  <template v-else-if="smAndDown">
    <v-card v-for="s in sites.data.value" :key="s.site_id" class="mb-3" @click="open(s.site_id)">
      <v-card-item :title="s.name" :subtitle="s.domain" />
      <v-card-text class="d-flex justify-space-between">
        <div>오늘 방문<div class="text-headline-small">{{ num(s.today_visits) }}</div></div>
        <div>7일 방문<div class="text-headline-small">{{ num(s.week_visits) }}</div></div>
        <div>누적 방문<div class="text-headline-small">{{ num(s.total_visits) }}</div></div>
      </v-card-text>
      <v-card-actions><v-btn color="primary" variant="tonal">통계 보기</v-btn></v-card-actions>
    </v-card>
  </template>

  <v-card v-else>
    <v-table hover>
      <thead>
        <tr>
          <th>이름 / 도메인</th>
          <th class="text-right">오늘 방문</th>
          <th class="text-right">7일 방문</th>
          <th class="text-right">누적 방문</th>
          <th />
        </tr>
      </thead>
      <tbody>
        <tr v-for="s in sites.data.value" :key="s.site_id" style="cursor: pointer" @click="open(s.site_id)">
          <td class="py-2">
            <RouterLink :to="`/sites/${s.site_id}`" class="text-primary" @click.stop>{{ s.name }}</RouterLink>
            <div class="text-body-small text-medium-emphasis">{{ s.domain }}</div>
          </td>
          <td class="text-right">{{ num(s.today_visits) }}</td>
          <td class="text-right">{{ num(s.week_visits) }}</td>
          <td class="text-right">{{ num(s.total_visits) }}</td>
          <td class="text-right text-no-wrap">
            <v-btn size="small" color="primary" variant="tonal" class="mr-2" :to="`/sites/${s.site_id}`" @click.stop>통계</v-btn>
            <v-btn size="small" variant="outlined" :to="`/sites/${s.site_id}/settings`" @click.stop>설정</v-btn>
          </td>
        </tr>
      </tbody>
    </v-table>
  </v-card>
</template>
