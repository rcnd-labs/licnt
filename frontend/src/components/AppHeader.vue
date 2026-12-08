<script setup lang="ts">
import { mdiChartBar, mdiLogout, mdiMenu } from '@mdi/js'
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { useDisplay } from 'vuetify'
import { api } from '../api'
import { errorText } from '../api/client'

const router = useRouter()
const failed = ref('')
const { xs } = useDisplay() // 휴대 기기는 메뉴 버튼으로 접는다

async function logout() {
  try {
    await api.logout()
    await router.push('/login')
  } catch (e) {
    failed.value = errorText(e)
  }
}
</script>

<template>
  <v-app-bar color="header" density="comfortable" flat>
    <RouterLink to="/" class="d-flex align-center text-title-large text-decoration-none mx-4" style="color: inherit">
      <v-icon :icon="mdiChartBar" class="mr-2" />licnt
    </RouterLink>
    <template v-if="!xs">
      <v-btn :active="$route.path === '/' || $route.path.startsWith('/sites')" @click="router.push('/')">사이트</v-btn>
      <v-btn to="/tokens">API 토큰</v-btn>
      <v-btn to="/system">시스템</v-btn>
      <v-spacer />
      <v-btn :prepend-icon="mdiLogout" @click="logout">로그아웃</v-btn>
    </template>
    <template v-else>
      <v-spacer />
      <v-menu>
        <template #activator="{ props: activator }">
          <v-btn v-bind="activator" :icon="mdiMenu" aria-label="메뉴" />
        </template>
        <v-list min-width="180">
          <v-list-item to="/" title="사이트" />
          <v-list-item to="/tokens" title="API 토큰" />
          <v-list-item to="/system" title="시스템" />
          <v-list-item title="로그아웃" @click="logout" />
        </v-list>
      </v-menu>
    </template>
  </v-app-bar>
  <v-snackbar :model-value="!!failed" @update:model-value="failed = ''">{{ failed }}</v-snackbar>
</template>
