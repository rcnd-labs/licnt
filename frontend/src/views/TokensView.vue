<!-- API 토큰 발급과 폐기. 토큰 원문은 발급 직후에만 화면(메모리)에 둔다. -->
<script setup lang="ts">
import { mdiKeyOutline, mdiPlus } from '@mdi/js'
import { computed, ref } from 'vue'
import { api, type Token } from '../api'
import { errorText } from '../api/client'
import InstallCode from '../components/InstallCode.vue'
import StateBlock from '../components/StateBlock.vue'
import { useLoad } from '../lib/load'

const list = useLoad(async () => {
  const [tokens, sites] = await Promise.all([api.tokens(), api.sites()])
  return { tokens: tokens.items, sites: sites.items }
})
void list.load()
const sites = computed(() => list.data.value?.sites ?? [])
const siteName = (siteId: string) => sites.value.find((s) => s.site_id === siteId)?.name ?? siteId
const day = (time: string) => new Date(time).toLocaleDateString('en-CA')

const creating = ref(false)
const name = ref('')
const siteId = ref<string>()
const secret = ref('')
const revoking = ref<Token>()
const busy = ref(false)
const failed = ref('')

function openCreate() {
  name.value = ''
  siteId.value = sites.value[0]?.site_id
  failed.value = ''
  creating.value = true
}

async function create() {
  if (busy.value || !name.value.trim() || !siteId.value) return
  busy.value = true
  failed.value = ''
  try {
    secret.value = (await api.createToken(name.value, siteId.value)).token
    creating.value = false
    await list.load()
  } catch (e) {
    failed.value = errorText(e)
  } finally {
    busy.value = false
  }
}

function openRevoke(token: Token) {
  failed.value = ''
  revoking.value = token
}

async function revoke() {
  if (busy.value || !revoking.value) return
  busy.value = true
  failed.value = ''
  try {
    await api.revokeToken(revoking.value.token_id)
    revoking.value = undefined
    await list.load()
  } catch (e) {
    failed.value = errorText(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="d-flex flex-wrap align-center ga-2 mb-4">
    <h1 class="text-headline-medium font-weight-bold">API 토큰</h1>
    <v-spacer />
    <v-btn color="primary" :prepend-icon="mdiPlus" :disabled="!sites.length" @click="openCreate">토큰 발급</v-btn>
  </div>

  <StateBlock v-if="list.loading.value || list.error.value || !list.data.value" :loading="list.loading.value" :slow="list.slow.value" :error="list.error.value" @retry="list.load" />
  <StateBlock
    v-else-if="!list.data.value.tokens.length"
    title="발급한 토큰이 없습니다"
    :text="sites.length ? '외부 프로그램에서 통계를 조회할 때 발급합니다.' : '먼저 사이트를 추가하세요.'"
    :icon="mdiKeyOutline"
  >
    <v-btn v-if="sites.length" color="primary" variant="tonal" class="mt-4" @click="openCreate">토큰 발급</v-btn>
  </StateBlock>
  <v-card v-else>
    <v-table>
      <thead>
        <tr><th>이름</th><th>대상 사이트</th><th>발급일</th><th>상태</th><th /></tr>
      </thead>
      <tbody>
        <tr v-for="t in list.data.value.tokens" :key="t.token_id">
          <td style="word-break: break-all">{{ t.name }}</td>
          <td>{{ siteName(t.site_id) }}</td>
          <td class="text-no-wrap">{{ day(t.created_at) }}</td>
          <td><v-chip size="small" :color="t.revoked_at ? undefined : 'success'">{{ t.revoked_at ? '폐기' : '사용 중' }}</v-chip></td>
          <td class="text-right"><v-btn v-if="!t.revoked_at" variant="text" color="error" @click="openRevoke(t)">폐기</v-btn></td>
        </tr>
      </tbody>
    </v-table>
  </v-card>

  <v-dialog v-model="creating" max-width="480">
    <v-card title="토큰 발급">
      <v-form @submit.prevent="create">
        <v-card-text class="d-flex flex-column ga-2">
          <v-alert v-if="failed" type="error" variant="tonal">{{ failed }}</v-alert>
          <v-text-field v-model="name" label="이름" maxlength="100" variant="outlined" autofocus />
          <v-select v-model="siteId" :items="sites" item-title="name" item-value="site_id" label="대상 사이트" variant="outlined" />
        </v-card-text>
        <v-card-actions>
          <v-spacer />
          <v-btn @click="creating = false">취소</v-btn>
          <v-btn type="submit" color="primary" variant="flat" :loading="busy" :disabled="!name.trim() || !siteId">발급</v-btn>
        </v-card-actions>
      </v-form>
    </v-card>
  </v-dialog>

  <!-- 바깥을 눌러 닫으면 토큰을 잃으므로 "닫기"로만 닫는다 -->
  <v-dialog :model-value="!!secret" max-width="520" persistent>
    <v-card title="토큰을 복사하세요">
      <v-card-text>
        <InstallCode :snippet="secret" label="토큰 복사" />
        <v-alert type="warning" variant="tonal" class="mt-4">이 창을 닫으면 다시 볼 수 없습니다.</v-alert>
      </v-card-text>
      <v-card-actions>
        <v-spacer />
        <v-btn @click="secret = ''">닫기</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>

  <v-dialog :model-value="!!revoking" max-width="420" @update:model-value="revoking = undefined">
    <v-card title="토큰을 폐기할까요?">
      <v-card-text>
        <v-alert v-if="failed" type="error" variant="tonal" class="mb-3">{{ failed }}</v-alert>
        "{{ revoking?.name }}" 토큰을 쓰는 프로그램은 더 이상 조회할 수 없습니다.
      </v-card-text>
      <v-card-actions>
        <v-spacer />
        <v-btn @click="revoking = undefined">취소</v-btn>
        <v-btn color="error" variant="flat" :loading="busy" @click="revoke">폐기</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>
